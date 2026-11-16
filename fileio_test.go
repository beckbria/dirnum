package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createTestFiles(t *testing.T, dir string, names []string) {
	t.Helper()
	for _, name := range names {
		err := os.WriteFile(filepath.Join(dir, name), []byte("test"), 0644)
		require.NoError(t, err)
	}
}

func TestReadFileNamesWithoutIgnoreFile(t *testing.T) {
	dir := t.TempDir()
	createTestFiles(t, dir, []string{
		"0000.jpg",
		"0001.jpg",
		"Thumbs.db",
	})

	got, err := ReadFileNames(dir)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"0000.jpg", "0001.jpg", "Thumbs.db"}, got)
}

func TestReadFileNamesWithIgnoreFile(t *testing.T) {
	dir := t.TempDir()
	ignoreContent := "\n  *.sh  \nfoo*.jpg\nnotes.txt\n\ntemp?.dat\nfile[1]+(test).txt\nThumbs.db\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".ignore"), []byte(ignoreContent), 0644))

	createTestFiles(t, dir, []string{
		"0000.jpg",
		"0001.jpg",
		"Thumbs.db",
		"build.sh",
		"a.sh",
		"sh.txt",
		"script.sh.bak",
		"foo.jpg",
		"foobar.jpg",
		"foo-123.jpg",
		"barfoo.jpg",
		"foo.png",
		"notes.txt",
		"temp1.dat",
		"temp12.dat",
		"file[1]+(test).txt",
	})

	got, err := ReadFileNames(dir)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{
		"0000.jpg",
		"0001.jpg",
		"sh.txt",
		"script.sh.bak",
		"barfoo.jpg",
		"foo.png",
		"temp12.dat",
	}, got)
}

func TestRenameFileRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.jpg"), []byte("content-a"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.jpg"), []byte("content-b"), 0644))

	err := RenameFile("a.jpg", "b.jpg", dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")

	aData, err := os.ReadFile(filepath.Join(dir, "a.jpg"))
	require.NoError(t, err)
	assert.Equal(t, "content-a", string(aData))

	bData, err := os.ReadFile(filepath.Join(dir, "b.jpg"))
	require.NoError(t, err)
	assert.Equal(t, "content-b", string(bData))
}

func TestRenameFilesStopsOnConflict(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "1-0.jpg"), []byte("c0"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "1-1.jpg"), []byte("c1"), 0644))

	renames := []RenameEntry{
		{oldName: "1-0.jpg", newName: "1-1.jpg"},
		{oldName: "1-1.jpg", newName: "1-2.jpg"},
	}
	err := RenameFiles(renames, dir)
	require.Error(t, err)

	_, err = os.Stat(filepath.Join(dir, "1-2.jpg"))
	assert.True(t, os.IsNotExist(err), "operation should have stopped before renaming 1-1.jpg to 1-2.jpg")
}

func TestRenameFilesOrderedEndToEnd(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "1-0-Foo.jpg"), []byte("foo"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "1-0.jpg"), []byte("c0"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "1-1.jpg"), []byte("c1"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "1-2.jpg"), []byte("c2"), 0644))

	ren := ComputeRenames([]string{"1-0-Foo.jpg", "1-0.jpg", "1-1.jpg", "1-2.jpg"}, []int{})
	require.NoError(t, RenameFiles(ren, dir))

	expected := map[string]string{
		"1-0-Foo.jpg": "foo",
		"1-1.jpg":     "c0",
		"1-2.jpg":     "c1",
		"1-3.jpg":     "c2",
	}
	for name, want := range expected {
		got, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		assert.Equal(t, want, string(got))
	}
	_, err := os.Stat(filepath.Join(dir, "1-0.jpg"))
	assert.True(t, os.IsNotExist(err))
}

func TestRenameFileCaseOnly(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "1.JPG"), []byte("c1"), 0644))

	require.NoError(t, RenameFile("1.JPG", "1.jpg", dir))
	got, err := os.ReadFile(filepath.Join(dir, "1.jpg"))
	require.NoError(t, err)
	assert.Equal(t, "c1", string(got))
}
