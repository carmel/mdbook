package mdb

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"uuid"

	_ "golang.org/x/image/webp"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/pirmd/epub"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"gopkg.in/yaml.v3"
)

type Container struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type Converter struct {
	book       *epub.Epub
	pkg        *epub.PackageDocument
	opfDir     string
	outDir     string
	imagePaths map[string]string
}

func UnpackEpub(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: mdb unpack_epub <file.epub> [outdir]")
	}

	input := args[0]
	out := ""
	if len(args) > 1 {
		out = args[1]
	}
	if out == "" {
		out = strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
	}

	st, err := os.Stat(input)
	if err != nil {
		return fmt.Errorf("stat input: %w", err)
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("input must be a regular EPUB file: %s", input)
	}

	if err := os.MkdirAll(
		filepath.Join(out, "chapters"), 0755,
	); err != nil {
		return err
	}
	if err := os.MkdirAll(
		filepath.Join(out, "assets"), 0755,
	); err != nil {
		return err
	}

	book, err := epub.Open(input)
	if err != nil {
		return fmt.Errorf("open EPUB: %w", err)
	}
	defer book.Close()

	pkg, err := book.Package()
	if err != nil {
		return fmt.Errorf("read package document: %w", err)
	}

	if pkg.Manifest == nil || pkg.Spine == nil || pkg.Metadata == nil {
		return errors.New("EPUB has incomplete package document")
	}

	opfDir, err := readOPFDirectory(input)
	if err != nil {
		return fmt.Errorf("read EPUB container: %w", err)
	}

	c := &Converter{
		book:       book,
		pkg:        pkg,
		opfDir:     opfDir,
		outDir:     out,
		imagePaths: make(map[string]string),
	}

	info, err := book.Information()
	if err != nil {
		return fmt.Errorf("read EPUB metadata: %w", err)
	}

	title := first(info.Title, strings.TrimSuffix(
		filepath.Base(input), filepath.Ext(input),
	))

	language := first(info.Language, "und")

	var authors []string
	for _, author := range info.Creator {
		if author.Role == "" ||
			strings.EqualFold(author.Role, "aut") ||
			strings.EqualFold(author.Role, "author") {
			if strings.TrimSpace(author.FullName) != "" {
				authors = append(authors, author.FullName)
			}
		}
	}

	description := strings.Join(info.Description, "\n")
	publisher := first(info.Publisher, "")

	manifest := Manifest{
		Format:  "MDB",
		Version: "1.0.0",
		Book: BookMetadata{
			ID:          uuid.New().String(),
			Title:       title,
			Author:      authors,
			Language:    language,
			Summary:     "summary.md",
			Description: description,
			Publisher:   publisher,
		},
		Content: ContentMetadata{
			Encoding: "UTF-8",
			Markdown: "GFM",
		},
	}

	// 建立 Manifest ID -> Item 的索引。
	items := make(map[string]epub.Item, len(pkg.Manifest.Items))
	for _, item := range pkg.Manifest.Items {
		items[item.ID] = item
	}

	// 先提取图片资源，建立 EPUB 路径到 MDB 路径的映射。
	if err := c.extractImages(pkg.Manifest.Items); err != nil {
		return fmt.Errorf("extract images: %w", err)
	}

	// 提取封面。
	if coverItem := findCover(pkg); coverItem != nil {
		data, err := c.readItem(coverItem.Href)
		if err != nil {
			return fmt.Errorf("read cover: %w", err)
		}

		jpegData, err := convertCoverToJPEG(data)
		if err != nil {
			return fmt.Errorf("convert cover: %w", err)
		}

		target := filepath.Join(out, "assets", "cover.jpg")
		if err := os.WriteFile(target, jpegData, 0644); err != nil {
			return err
		}

		manifest.Book.Cover = "assets/cover.jpg"
	}

	// 按照 Spine 的阅读顺序转换章节。
	for _, ref := range pkg.Spine.Itemrefs {
		item, ok := items[ref.IDref]
		if !ok {
			return fmt.Errorf(
				"spine references missing manifest item: %s",
				ref.IDref,
			)
		}

		// 非线性资源不属于默认连续阅读内容。
		if strings.EqualFold(ref.Linear, "no") {
			continue
		}

		if item.MediaType != "application/xhtml+xml" &&
			item.MediaType != "text/html" {
			continue
		}

		data, err := c.readItem(item.Href)
		if err != nil {
			return fmt.Errorf(
				"read chapter %s: %w", item.Href, err,
			)
		}

		md, chapterTitle, err := c.convertChapter(
			data, item.Href,
		)
		if err != nil {
			return fmt.Errorf(
				"convert chapter %s: %w", item.Href, err,
			)
		}

		if strings.TrimSpace(md) == "" {
			continue
		}

		index := len(manifest.Content.Chapters) + 1
		filename := fmt.Sprintf("%04d.md", index)
		relative := path.Join("chapters", filename)

		if chapterTitle == "" {
			chapterTitle = fmt.Sprintf("Chapter %d", index)
		}

		target := filepath.Join(
			out, "chapters", filename,
		)

		if err := os.WriteFile(
			target, []byte(strings.TrimSpace(md)+"\n"), 0644,
		); err != nil {
			return err
		}

		manifest.Content.Chapters = append(
			manifest.Content.Chapters,
			Chapter{
				Title: chapterTitle,
				File:  relative,
			},
		)

		fmt.Printf("[%03d] %s\n", index, chapterTitle)
	}

	if len(manifest.Content.Chapters) == 0 {
		return errors.New("no readable chapters found")
	}

	// summary.md
	summary := strings.TrimSpace(description)
	if summary == "" {
		summary = fmt.Sprintf("# %s\n", title)
	}

	if err := os.WriteFile(
		filepath.Join(out, "summary.md"),
		[]byte(summary+"\n"),
		0644,
	); err != nil {
		return err
	}

	// manifest.yaml
	data, err := yaml.Marshal(manifest)
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}

	if err := os.WriteFile(
		filepath.Join(out, "manifest.yaml"),
		data,
		0644,
	); err != nil {
		return err
	}

	fmt.Printf("\nTitle: %s\n", title)
	fmt.Printf("Authors: %s\n", strings.Join(authors, ", "))
	fmt.Printf("Chapters: %d\n", len(manifest.Content.Chapters))

	return nil
}

// readOPFDirectory 从 EPUB container.xml 获取 OPF 文件所在目录。
func readOPFDirectory(epubPath string) (string, error) {
	zr, err := zip.OpenReader(epubPath)
	if err != nil {
		return "", err
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.Name != "META-INF/container.xml" {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return "", err
		}

		var container Container
		err = xml.NewDecoder(rc).Decode(&container)
		rc.Close()

		if err != nil {
			return "", err
		}

		if len(container.Rootfiles) == 0 {
			return "", errors.New("container has no rootfile")
		}

		fullPath := path.Clean(container.Rootfiles[0].FullPath)
		if strings.HasPrefix(fullPath, "/") ||
			fullPath == ".." ||
			strings.HasPrefix(fullPath, "../") {
			return "", errors.New("invalid OPF path")
		}

		return path.Dir(fullPath), nil
	}

	return "", errors.New("META-INF/container.xml not found")
}

// readItem 通过 pirmd/epub 读取 Manifest 中的资源。
func (c *Converter) readItem(href string) ([]byte, error) {
	f, err := c.book.OpenItem(href)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return io.ReadAll(f)
}

func findCover(pkg *epub.PackageDocument) *epub.Item {
	if pkg.Manifest == nil {
		return nil
	}

	// EPUB 3: properties="cover-image"
	for i := range pkg.Manifest.Items {
		item := &pkg.Manifest.Items[i]
		for _, property := range strings.Fields(item.Properties) {
			if property == "cover-image" {
				return item
			}
		}
	}

	// EPUB 2: <meta name="cover" content="cover-image-id"/>
	if pkg.Metadata != nil {
		for _, meta := range pkg.Metadata.Meta {
			if meta.Meta != nil &&
				meta.Name == "cover" {
				for i := range pkg.Manifest.Items {
					if pkg.Manifest.Items[i].ID == meta.Content {
						return &pkg.Manifest.Items[i]
					}
				}
			}
		}
	}

	return nil
}

func (c *Converter) extractImages(items []epub.Item) error {
	index := 0

	for _, item := range items {
		if !strings.HasPrefix(item.MediaType, "image/") {
			continue
		}

		data, err := c.readItem(item.Href)
		if err != nil {
			// 某些 EPUB 会声明远程资源，无法从包内读取。
			continue
		}

		ext := strings.ToLower(path.Ext(item.Href))
		if ext == "" {
			extensions, _ := mime.ExtensionsByType(item.MediaType)
			if len(extensions) > 0 {
				ext = extensions[0]
			}
		}
		if ext == "" {
			ext = ".bin"
		}

		index++
		filename := fmt.Sprintf("image-%04d%s", index, ext)
		relative := path.Join("assets", filename)

		target := filepath.Join(
			c.outDir, filepath.FromSlash(relative),
		)

		if err := os.WriteFile(target, data, 0644); err != nil {
			return err
		}

		archivePath, err := c.resolveEPUBPath(item.Href)
		if err != nil {
			return err
		}

		c.imagePaths[archivePath] = relative
	}

	return nil
}

// resolveEPUBPath 将 Manifest href 转换成 ZIP 内的完整路径。
func (c *Converter) resolveEPUBPath(href string) (string, error) {
	u, err := url.Parse(href)
	if err != nil {
		return "", err
	}

	if u.IsAbs() {
		return "", errors.New("external resource is not supported")
	}

	decoded, err := url.PathUnescape(u.Path)
	if err != nil {
		return "", err
	}

	if strings.HasPrefix(decoded, "/") {
		return "", errors.New("absolute resource path")
	}

	result := path.Clean(path.Join(c.opfDir, decoded))

	if result == ".." || strings.HasPrefix(result, "../") {
		return "", errors.New("resource path escapes EPUB root")
	}

	return result, nil
}

func (c *Converter) convertChapter(
	data []byte,
	href string,
) (string, string, error) {
	// 处理 EPUB 中可能存在的非 UTF-8 XHTML。
	reader, err := charset.NewReader(
		bytes.NewReader(data), "",
	)
	if err != nil {
		return "", "", err
	}

	doc, err := html.Parse(reader)
	if err != nil {
		return "", "", err
	}

	chapterPath, err := c.resolveEPUBPath(href)
	if err != nil {
		return "", "", err
	}

	title := findHeading(doc)

	// 改写 HTML 图片引用，再交给 HTML -> Markdown 转换器。
	if err := c.rewriteHTMLImages(doc, chapterPath); err != nil {
		return "", "", err
	}

	md, err := htmltomarkdown.ConvertNode(doc)
	if err != nil {
		return "", "", err
	}

	return strings.TrimSpace(string(md)), title, nil
}

func (c *Converter) rewriteHTMLImages(
	root *html.Node,
	chapterPath string,
) error {
	var walk func(*html.Node) error

	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode && n.Data == "img" {
			for i := range n.Attr {
				if n.Attr[i].Key != "src" {
					continue
				}

				src := strings.TrimSpace(n.Attr[i].Val)
				u, err := url.Parse(src)
				if err != nil {
					continue
				}

				if u.IsAbs() || u.Scheme != "" ||
					strings.HasPrefix(src, "data:") {
					continue
				}

				decoded, err := url.PathUnescape(u.Path)
				if err != nil {
					continue
				}

				resolved := path.Clean(
					path.Join(path.Dir(chapterPath), decoded),
				)

				target, ok := c.imagePaths[resolved]
				if !ok {
					continue
				}

				// Markdown 文件位于 chapters/，图片位于 assets/。
				n.Attr[i].Val = "../" + target
			}
		}

		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child); err != nil {
				return err
			}
		}

		return nil
	}

	return walk(root)
}

func findHeading(root *html.Node) string {
	var result string

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if result != "" {
			return
		}

		if n.Type == html.ElementNode &&
			(n.Data == "h1" || n.Data == "h2" || n.Data == "h3") {
			result = strings.TrimSpace(textContent(n))
			return
		}

		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(root)
	return result
}

func textContent(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}

	var b strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		b.WriteString(textContent(child))
	}
	return b.String()
}

func convertCoverToJPEG(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode cover image: %w", err)
	}

	bounds := img.Bounds()
	canvas := image.NewRGBA(bounds)

	// JPEG 不支持透明通道，使用白色背景。
	draw.Draw(
		canvas,
		bounds,
		&image.Uniform{C: image.White},
		image.Point{},
		draw.Src,
	)

	draw.Draw(
		canvas,
		bounds,
		img,
		bounds.Min,
		draw.Over,
	)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, canvas, &jpeg.Options{
		Quality: 92,
	}); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func first(values []string, fallback string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return fallback
}
