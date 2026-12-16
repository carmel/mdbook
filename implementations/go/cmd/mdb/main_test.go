package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/carmel/mdbook/implementations/go/mdb"
)

func TestUnpackEpub(t *testing.T) {
	if err := mdb.UnpackEpub([]string{"伊索寓言.epub"}); err != nil {
		fmt.Fprintln(os.Stderr, "conversion failed:", err)
		os.Exit(1)
	}
}

func TestPack(t *testing.T) {
	err := cmdPack([]string{"伊索寓言"})
	if err != nil {
		t.Error(err)
	}
}

func TestUnpack(t *testing.T) {
	err := cmdUnpack([]string{"伊索寓言.mdb"})
	if err != nil {
		t.Error(err)
	}
}
