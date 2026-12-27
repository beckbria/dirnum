package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidFiles(t *testing.T) {
	valid := []string{
		"0000.jpg",
		"0001.gif",
		"0002-0.jpg",
		"0002-1.jpeg",
		"0002-2-foo.jpg",
		"0002-3-FOO.jpg",
		"0003-bar.gif",
		"0004.JPG",
		"0005.GIF",
		"0006.JpG",
		"0007-0-Foo-Bar.jpg",
		"0007-1-Foo-Bar.jpg",
		"0008-Foo-It's Nice.jpg",
		"0009-0-Name One, Second Name-Descriptive Sentence Here.jpg",
		"0009-1.jpg",
		"0010-0foo.jpg",
		"0011-Foo-Bar123.jpg"}

	noErrors := make(ValidationErrors)
	errors, _ := ValidateFileNames(valid, false, false)
	assert.Equal(t, noErrors, errors)
}

func TestParseFileNameExtension(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"0000.JPG", "jpg"},
		{"0001.GIF", "gif"},
		{"0002-0.JPEG", "jpg"},
		{"0002-1.JpG", "jpg"},
	}

	for _, tc := range tests {
		actual, err := ParseFileName(tc.input)
		assert.NoError(t, err)
		assert.Equal(t, tc.expected, actual.extension)
	}
}

func TestParseFileNameSecondaryDescriptor(t *testing.T) {
	tests := []struct {
		input                       string
		expectedMajor               int
		expectedMinor               int
		expectedDescriptor          string
		expectedSecondaryDescriptor string
		expectedExt                 string
	}{
		{
			input:                       "1234-5-Name One, Second Name-Descriptive Sentence Here.jpg",
			expectedMajor:               1234,
			expectedMinor:               5,
			expectedDescriptor:          "-Name One, Second Name",
			expectedSecondaryDescriptor: "-Descriptive Sentence Here",
			expectedExt:                 "jpg",
		},
		{
			input:                       "2-2-foo-bar.jpg",
			expectedMajor:               2,
			expectedMinor:               2,
			expectedDescriptor:          "-foo",
			expectedSecondaryDescriptor: "-bar",
			expectedExt:                 "jpg",
		},
		{
			input:                       "2-2-foo.jpg",
			expectedMajor:               2,
			expectedMinor:               2,
			expectedDescriptor:          "-foo",
			expectedSecondaryDescriptor: "",
			expectedExt:                 "jpg",
		},
		{
			input:                       "3-Tag-It's A Test.jpg",
			expectedMajor:               3,
			expectedMinor:               NoVersion,
			expectedDescriptor:          "-Tag",
			expectedSecondaryDescriptor: "-It's A Test",
			expectedExt:                 "jpg",
		},
	}

	for _, tc := range tests {
		actual, err := ParseFileName(tc.input)
		assert.NoError(t, err)
		assert.Equal(t, tc.expectedMajor, actual.major)
		assert.Equal(t, tc.expectedMinor, actual.minor)
		assert.Equal(t, tc.expectedDescriptor, actual.descriptor)
		assert.Equal(t, tc.expectedSecondaryDescriptor, actual.secondaryDescriptor)
		assert.Equal(t, tc.expectedExt, actual.extension)
		assert.Equal(t, tc.input, actual.String())
	}
}

func TestInvalidFiles(t *testing.T) {
	invalid := []string{
		"0-0-0ff.jpg",
		"0000.mp4",
		"foo.jpg",
		"0000foo.jpg",
		"0000-Foo-Bar, Baz.jpg",
		"0000-Foo-Bar-Baz.jpg"}

	for _, i := range invalid {
		errors, _ := ValidateFileNames([]string{i}, false, false)
		_, found := errors[i]
		assert.True(t, found, i)
	}
}

func TestRenameFillGaps(t *testing.T) {
	files := []string{"1.jpg", "2-Foo.jpg", "5-0-Foo.jpg", "5-1.jpg", "5-2.jpg", "6.jpg"}
	expected := []RenameEntry{
		{oldName: "5-0-Foo.jpg", newName: "0-0-Foo.jpg"},
		{oldName: "5-1.jpg", newName: "0-1.jpg"},
		{oldName: "5-2.jpg", newName: "0-2.jpg"},
		{oldName: "6.jpg", newName: "3.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{0, 3, 4}))
}

func TestMissingZero(t *testing.T) {
	files := []string{"0.jpg", "0-1.jpg", "0-2-Foo.jpg"}
	expectedRenames := []RenameEntry{
		{oldName: "0.jpg", newName: "0-0.jpg"},
	}
	expectedErrors := ValidationErrors{
		"0.jpg": []string{"Minor version numbering must start with 0: 0.jpg"},
	}

	errors, unused := ValidateFileNames(files, true, false)
	assert.Equal(t, expectedErrors, errors)
	assert.ElementsMatch(t, expectedRenames, ComputeRenames(files, unused))
}

func TestMissingZeroWithDescriptor(t *testing.T) {
	files := []string{"0-Bar Baz.jpg", "0-1.jpg"}
	expectedRenames := []RenameEntry{
		{oldName: "0-Bar Baz.jpg", newName: "0-0-Bar Baz.jpg"},
	}
	expectedErrors := ValidationErrors{
		"0-Bar Baz.jpg": []string{"Minor version numbering must start with 0: 0-Bar Baz.jpg"},
	}

	errors, unused := ValidateFileNames(files, true, false)
	assert.Equal(t, expectedErrors, errors)
	assert.ElementsMatch(t, expectedRenames, ComputeRenames(files, unused))
}

func TestRenameFillGapsEmpty(t *testing.T) {
	assert.ElementsMatch(t, []RenameEntry{}, ComputeRenames([]string{}, []int{}))
}

func TestRenameFillGapsExactlyOne(t *testing.T) {
	files := []string{"1.jpg"}
	expected := []RenameEntry{
		{oldName: "1.jpg", newName: "0.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{0}))
}

func TestRenameFillGapsExactlyOneHighNumber(t *testing.T) {
	files := []string{"5.jpg"}
	expected := []RenameEntry{
		{oldName: "5.jpg", newName: "0.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{0, 1, 2, 3, 4}))
}

func TestRenameFillGapsExactlyTwoStartHole(t *testing.T) {
	files := []string{"1.jpg", "2.jpg"}
	expected := []RenameEntry{
		{oldName: "2.jpg", newName: "0.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{0}))
}

func TestRenameFillGapsExactlyTwoMidHole(t *testing.T) {
	files := []string{"0.jpg", "2.jpg"}
	expected := []RenameEntry{
		{oldName: "2.jpg", newName: "1.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{1}))
}

func TestRenameFillGapsExactlyTwoTwoHoles(t *testing.T) {
	files := []string{"1.jpg", "3.jpg"}
	expected := []RenameEntry{
		{oldName: "3.jpg", newName: "0.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{0, 2}))
}

func TestRenameFillGapsManyMinorVersions(t *testing.T) {
	files := []string{"0.jpg", "2.jpg", "4-0.jpg", "4-1.jpg", "4-2.jpg", "4-3.jpg", "4-4.jpg", "4-5.jpg"}
	expected := []RenameEntry{
		{oldName: "4-0.jpg", newName: "1-0.jpg"},
		{oldName: "4-1.jpg", newName: "1-1.jpg"},
		{oldName: "4-2.jpg", newName: "1-2.jpg"},
		{oldName: "4-3.jpg", newName: "1-3.jpg"},
		{oldName: "4-4.jpg", newName: "1-4.jpg"},
		{oldName: "4-5.jpg", newName: "1-5.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{1, 3}))
}

func TestRenameFillGapsPenultimateManyMinorVersions(t *testing.T) {
	files := []string{"0.jpg", "2.jpg", "4-0.jpg", "4-1.jpg", "4-2.jpg", "4-3.jpg", "4-4.jpg", "4-5.jpg", "5.jpg"}
	expected := []RenameEntry{
		{oldName: "4-0.jpg", newName: "1-0.jpg"},
		{oldName: "4-1.jpg", newName: "1-1.jpg"},
		{oldName: "4-2.jpg", newName: "1-2.jpg"},
		{oldName: "4-3.jpg", newName: "1-3.jpg"},
		{oldName: "4-4.jpg", newName: "1-4.jpg"},
		{oldName: "4-5.jpg", newName: "1-5.jpg"},
		{oldName: "5.jpg", newName: "3.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{1, 3}))
}

func TestRenameMajorVersionDigits(t *testing.T) {
	files := []string{"0.jpg", "1.jpg", "2.jpg", "3.jpg", "4.jpg", "5.jpg", "6.jpg", "7.jpg", "8.jpg", "9.jpg", "10.jpg"}
	expected := []RenameEntry{
		{oldName: "0.jpg", newName: "00.jpg"},
		{oldName: "1.jpg", newName: "01.jpg"},
		{oldName: "2.jpg", newName: "02.jpg"},
		{oldName: "3.jpg", newName: "03.jpg"},
		{oldName: "4.jpg", newName: "04.jpg"},
		{oldName: "5.jpg", newName: "05.jpg"},
		{oldName: "6.jpg", newName: "06.jpg"},
		{oldName: "7.jpg", newName: "07.jpg"},
		{oldName: "8.jpg", newName: "08.jpg"},
		{oldName: "9.jpg", newName: "09.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{}))
}

func TestRenameMinorVersionDigits(t *testing.T) {
	files := []string{"0.jpg", "1-0.jpg", "2-1.jpg", "2-3.jpg", "3-0.jpg", "3-1.jpg", "3-2.jpg", "3-3.jpg", "3-4.jpg", "3-5.jpg", "3-6.jpg", "3-7.jpg", "3-8.jpg", "3-9.jpg", "3-10.jpg"}
	expected := []RenameEntry{
		{oldName: "1-0.jpg", newName: "1.jpg"},
		{oldName: "2-1.jpg", newName: "2-0.jpg"},
		{oldName: "2-3.jpg", newName: "2-1.jpg"},
		{oldName: "3-0.jpg", newName: "3-00.jpg"},
		{oldName: "3-1.jpg", newName: "3-01.jpg"},
		{oldName: "3-2.jpg", newName: "3-02.jpg"},
		{oldName: "3-3.jpg", newName: "3-03.jpg"},
		{oldName: "3-4.jpg", newName: "3-04.jpg"},
		{oldName: "3-5.jpg", newName: "3-05.jpg"},
		{oldName: "3-6.jpg", newName: "3-06.jpg"},
		{oldName: "3-7.jpg", newName: "3-07.jpg"},
		{oldName: "3-8.jpg", newName: "3-08.jpg"},
		{oldName: "3-9.jpg", newName: "3-09.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{}))
}

func TestComputeStats(t *testing.T) {
	files := []string{
		"0-Foo.jpg",
		"1-0-Bar.jpg",
		"1-1-Foo, Baz.jpg",
		"2.jpg",   // No stats
		"foo.jpg", // Invalid
	}
	expected := []MetadataStat{
		{tag: "Foo", files: []string{"0-Foo.jpg", "1-1-Foo, Baz.jpg"}},
		{tag: "Bar", files: []string{"1-0-Bar.jpg"}},
		{tag: "Baz", files: []string{"1-1-Foo, Baz.jpg"}},
	}

	actual := ComputeStats(files)
	assert.ElementsMatch(t, expected, actual)
}

func TestSortStatsAlphabetical(t *testing.T) {
	stats := []MetadataStat{
		{tag: "Foo", files: []string{"1.jpg", "2.jpg"}},
		{tag: "Bar", files: []string{"3.jpg"}},
		{tag: "Apple", files: []string{"4.jpg"}},
	}

	SortStatsAlphabetical(stats)

	expected := []MetadataStat{
		{tag: "Apple", files: []string{"4.jpg"}},
		{tag: "Bar", files: []string{"3.jpg"}},
		{tag: "Foo", files: []string{"1.jpg", "2.jpg"}},
	}
	assert.Equal(t, expected, stats)
}

func TestSortStatsByFrequency(t *testing.T) {
	stats := []MetadataStat{
		{tag: "Apple", files: []string{"4.jpg"}},
		{tag: "Foo", files: []string{"1.jpg", "2.jpg"}},
		{tag: "Bar", files: []string{"3.jpg"}},
		{tag: "Zeta", files: []string{"5.jpg", "6.jpg"}},
	}

	SortStatsByFrequency(stats)

	expected := []MetadataStat{
		{tag: "Foo", files: []string{"1.jpg", "2.jpg"}},
		{tag: "Zeta", files: []string{"5.jpg", "6.jpg"}},
		{tag: "Apple", files: []string{"4.jpg"}},
		{tag: "Bar", files: []string{"3.jpg"}},
	}
	assert.Equal(t, expected, stats)
}

func TestAppendBasic(t *testing.T) {
	files := []string{"1-0.jpg", "1-1.jpg", "2-0.jpg", "2-1.jpg", "2-2.jpg"}
	// Append 2 onto 1
	expected := []RenameEntry{
		{oldName: "2-0.jpg", newName: "1-2.jpg"},
		{oldName: "2-1.jpg", newName: "1-3.jpg"},
		{oldName: "2-2.jpg", newName: "1-4.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeAppend(files, 2, 1))
}

func TestAppendWithTags(t *testing.T) {
	files := []string{"1-0-Foo.jpg", "1-1-Bar.jpg", "2-0-Baz.jpg", "2-1.jpg"}
	// Append 2 onto 1
	expected := []RenameEntry{
		{oldName: "2-0-Baz.jpg", newName: "1-2-Baz.jpg"},
		{oldName: "2-1.jpg", newName: "1-3.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeAppend(files, 2, 1))
}

func TestAppendToSingleNoVersion(t *testing.T) {
	// 1 has no minor version. 2 will be appended.
	// 1 becomes 1-0, and 2-0 becomes 1-1, etc.
	files := []string{"1.jpg", "2-0.jpg", "2-1.jpg"}
	expected := []RenameEntry{
		{oldName: "1.jpg", newName: "1-0.jpg"},
		{oldName: "2-0.jpg", newName: "1-1.jpg"},
		{oldName: "2-1.jpg", newName: "1-2.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeAppend(files, 2, 1))
}

func TestAppendToEmpty(t *testing.T) {
	// 'onto' group doesn't exist yet, we just move 'from' to 'onto'
	// Minor numbers should start from 0 because NoVersion defaults max to -1, which increments to 0 for the first
	files := []string{"2-0.jpg", "2-1.jpg", "3-0.jpg"}
	expected := []RenameEntry{
		{oldName: "2-0.jpg", newName: "1-0.jpg"},
		{oldName: "2-1.jpg", newName: "1-1.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeAppend(files, 2, 1))
}

func TestAppendDigitsResized(t *testing.T) {
	// 1 has 9 items (0-8), when we append 2, it will exceed 9 items, requiring 2 digits for minor version.
	// So 1-0 becomes 1-00, ..., 1-8 becomes 1-08, and the appended ones become 1-09, 1-10, etc.
	files := []string{
		"1-0.jpg", "1-1.jpg", "1-2.jpg", "1-3.jpg", "1-4.jpg", "1-5.jpg", "1-6.jpg", "1-7.jpg", "1-8.jpg",
		"2-0.jpg", "2-1.jpg",
	}
	expected := []RenameEntry{
		{oldName: "1-0.jpg", newName: "1-00.jpg"},
		{oldName: "1-1.jpg", newName: "1-01.jpg"},
		{oldName: "1-2.jpg", newName: "1-02.jpg"},
		{oldName: "1-3.jpg", newName: "1-03.jpg"},
		{oldName: "1-4.jpg", newName: "1-04.jpg"},
		{oldName: "1-5.jpg", newName: "1-05.jpg"},
		{oldName: "1-6.jpg", newName: "1-06.jpg"},
		{oldName: "1-7.jpg", newName: "1-07.jpg"},
		{oldName: "1-8.jpg", newName: "1-08.jpg"},
		{oldName: "2-0.jpg", newName: "1-09.jpg"},
		{oldName: "2-1.jpg", newName: "1-10.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeAppend(files, 2, 1))
}

func TestAppendIgnoreOtherFiles(t *testing.T) {
	// 2.jpeg would normally be renamed to 2.jpg when naming normalizes extensions.
	// We verify that since major 2 is not part of the append operation, it gets ignored.
	files := []string{"1.jpg", "2.jpeg", "3.jpg"}
	expected := []RenameEntry{
		{oldName: "1.jpg", newName: "1-0.jpg"},
		{oldName: "3.jpg", newName: "1-1.jpg"},
	}
	assert.ElementsMatch(t, expected, ComputeAppend(files, 3, 1))
}

func TestComputeStats_IgnoresSecondaryDescriptor(t *testing.T) {
	files := []string{
		"1234-5-Name One, Second Name-Descriptive Sentence Here.jpg",
		"1234-6-Name One-Another Sentence.jpg",
		"1235-0-Third Name-Sentence.jpg",
	}
	expected := []MetadataStat{
		{tag: "Name One", files: []string{
			"1234-5-Name One, Second Name-Descriptive Sentence Here.jpg",
			"1234-6-Name One-Another Sentence.jpg",
		}},
		{tag: "Second Name", files: []string{
			"1234-5-Name One, Second Name-Descriptive Sentence Here.jpg",
		}},
		{tag: "Third Name", files: []string{
			"1235-0-Third Name-Sentence.jpg",
		}},
	}

	actual := ComputeStats(files)
	assert.ElementsMatch(t, expected, actual)
}

func TestRenamePreservesSecondaryDescriptor(t *testing.T) {
	files := []string{
		"1.jpg",
		"2-Tag-Description One.jpg",
		"5-0-Tag One, Tag Two-Description Two.jpg",
		"5-1-Tag-Don't Forget.jpg",
		"6.jpg",
	}
	expected := []RenameEntry{
		{
			oldName: "5-0-Tag One, Tag Two-Description Two.jpg",
			newName: "0-0-Tag One, Tag Two-Description Two.jpg",
		},
		{
			oldName: "5-1-Tag-Don't Forget.jpg",
			newName: "0-1-Tag-Don't Forget.jpg",
		},
		{
			oldName: "6.jpg",
			newName: "3.jpg",
		},
	}
	assert.ElementsMatch(t, expected, ComputeRenames(files, []int{0, 3, 4}))
}

func TestAppendPreservesSecondaryDescriptor(t *testing.T) {
	files := []string{
		"1-0-Foo-First Note.jpg",
		"1-1-Bar-Second Note.jpg",
		"2-0-Baz-Don't Panic.jpg",
		"2-1-Qux-Final Note.jpg",
	}
	expected := []RenameEntry{
		{
			oldName: "2-0-Baz-Don't Panic.jpg",
			newName: "1-2-Baz-Don't Panic.jpg",
		},
		{
			oldName: "2-1-Qux-Final Note.jpg",
			newName: "1-3-Qux-Final Note.jpg",
		},
	}
	assert.ElementsMatch(t, expected, ComputeAppend(files, 2, 1))
}

func TestComputeRenamesOrderAvoidsOverwrite(t *testing.T) {
	files := []string{"1-0-Foo.jpg", "1-0.jpg", "1-1.jpg", "1-2.jpg"}
	expected := []RenameEntry{
		{oldName: "1-2.jpg", newName: "1-3.jpg"},
		{oldName: "1-1.jpg", newName: "1-2.jpg"},
		{oldName: "1-0.jpg", newName: "1-1.jpg"},
	}
	assert.Equal(t, expected, ComputeRenames(files, []int{}))
}

func TestOrderRenames(t *testing.T) {
	// Forward chain: 1.jpg -> 0.jpg must run before 2.jpg -> 1.jpg
	forward := []RenameEntry{
		{oldName: "1.jpg", newName: "0.jpg"},
		{oldName: "2.jpg", newName: "1.jpg"},
	}
	assert.Equal(t, forward, orderRenames(forward))

	// Reverse chain: 1-1.jpg -> 1-2.jpg must run before 1-0.jpg -> 1-1.jpg
	reverse := []RenameEntry{
		{oldName: "1-0.jpg", newName: "1-1.jpg"},
		{oldName: "1-1.jpg", newName: "1-2.jpg"},
	}
	assert.Equal(t, []RenameEntry{
		{oldName: "1-1.jpg", newName: "1-2.jpg"},
		{oldName: "1-0.jpg", newName: "1-1.jpg"},
	}, orderRenames(reverse))

	// Cycle: should not drop entries or hang
	cycle := []RenameEntry{
		{oldName: "a.jpg", newName: "b.jpg"},
		{oldName: "b.jpg", newName: "a.jpg"},
	}
	assert.Equal(t, cycle, orderRenames(cycle))
}

func TestPromptReader(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		defaultNo      bool
		expectedResult bool
		expectedPrompt string
	}{
		{
			name:           "defaultNo empty line defaults to false",
			input:          "\n",
			defaultNo:      true,
			expectedResult: false,
			expectedPrompt: "Proceed? (y/N): ",
		},
		{
			name:           "defaultNo whitespace defaults to false",
			input:          "   \n",
			defaultNo:      true,
			expectedResult: false,
			expectedPrompt: "Proceed? (y/N): ",
		},
		{
			name:           "defaultNo explicit n",
			input:          "n\n",
			defaultNo:      true,
			expectedResult: false,
			expectedPrompt: "Proceed? (y/N): ",
		},
		{
			name:           "defaultNo explicit Y",
			input:          "Y\n",
			defaultNo:      true,
			expectedResult: true,
			expectedPrompt: "Proceed? (y/N): ",
		},
		{
			name:           "defaultNo explicit yes",
			input:          "yes\n",
			defaultNo:      true,
			expectedResult: true,
			expectedPrompt: "Proceed? (y/N): ",
		},
		{
			name:           "defaultNo invalid then empty defaults to false",
			input:          "maybe\n\n",
			defaultNo:      true,
			expectedResult: false,
			expectedPrompt: "Proceed? (y/N): Proceed? (y/N): ",
		},
		{
			name:           "defaultNo invalid then y",
			input:          "maybe\ny\n",
			defaultNo:      true,
			expectedResult: true,
			expectedPrompt: "Proceed? (y/N): Proceed? (y/N): ",
		},
		{
			name:           "defaultNo immediate EOF defaults to false",
			input:          "",
			defaultNo:      true,
			expectedResult: false,
			expectedPrompt: "Proceed? (y/N): ",
		},
		{
			name:           "no default reprompts on empty line",
			input:          "\ny\n",
			defaultNo:      false,
			expectedResult: true,
			expectedPrompt: "Proceed? (y/n): Proceed? (y/n): ",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			res, err := promptReader(bufio.NewReader(strings.NewReader(tc.input)), &out, "Proceed?", tc.defaultNo)
			require.NoError(t, err)
			assert.Equal(t, tc.expectedResult, res)
			assert.Equal(t, tc.expectedPrompt, out.String())
		})
	}
}

func createTempDirWithFiles(t *testing.T, names []string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("data"), 0644))
	}
	return dir
}

func TestRunWithErrorsDefaultNo(t *testing.T) {
	dir := createTempDirWithFiles(t, []string{"bad.jpg", "0.jpg", "2.jpg"})
	cfg := runConfig{
		dir:             dir,
		ignoreMajor:     true,
		ignoreMinorZero: true,
		renumber:        true,
		appendFrom:      -1,
		appendOnto:      -1,
	}

	var out bytes.Buffer
	err := run(cfg, bufio.NewReader(strings.NewReader("\n")), &out)
	require.NoError(t, err)

	output := out.String()
	assert.Contains(t, output, `"bad.jpg": bad filename: bad.jpg`)
	assert.Contains(t, output, "Errors were found. Proceed? (y/N): ")
	assert.NotContains(t, output, "Proposed renames")
	assert.NotContains(t, output, "2.jpg => 1.jpg")
	assert.NotContains(t, output, "Rename files?")

	_, statErr := os.Stat(filepath.Join(dir, "2.jpg"))
	assert.NoError(t, statErr)
}

func TestRunWithErrorsExplicitNo(t *testing.T) {
	dir := createTempDirWithFiles(t, []string{"bad.jpg", "0.jpg", "2.jpg"})
	cfg := runConfig{
		dir:             dir,
		ignoreMajor:     true,
		ignoreMinorZero: true,
		renumber:        true,
		appendFrom:      -1,
		appendOnto:      -1,
	}

	var out bytes.Buffer
	err := run(cfg, bufio.NewReader(strings.NewReader("n\n")), &out)
	require.NoError(t, err)

	output := out.String()
	assert.Contains(t, output, `"bad.jpg": bad filename: bad.jpg`)
	assert.Contains(t, output, "Errors were found. Proceed? (y/N): ")
	assert.NotContains(t, output, "Proposed renames")
	assert.NotContains(t, output, "2.jpg => 1.jpg")
}

func TestRunWithErrorsProceedThenDeclineRename(t *testing.T) {
	dir := createTempDirWithFiles(t, []string{"bad.jpg", "0.jpg", "2.jpg"})
	cfg := runConfig{
		dir:             dir,
		ignoreMajor:     true,
		ignoreMinorZero: true,
		renumber:        true,
		appendFrom:      -1,
		appendOnto:      -1,
	}

	var out bytes.Buffer
	err := run(cfg, bufio.NewReader(strings.NewReader("y\nn\n")), &out)
	require.NoError(t, err)

	output := out.String()
	errIdx := strings.Index(output, `"bad.jpg": bad filename: bad.jpg`)
	proceedIdx := strings.Index(output, "Errors were found. Proceed? (y/N): ")
	proposedIdx := strings.Index(output, "Proposed renames:")
	renameEntryIdx := strings.Index(output, "2.jpg => 1.jpg")
	renamePromptIdx := strings.Index(output, "Rename files? (y/n): ")

	assert.GreaterOrEqual(t, errIdx, 0)
	assert.Greater(t, proceedIdx, errIdx)
	assert.Greater(t, proposedIdx, proceedIdx)
	assert.Greater(t, renameEntryIdx, proposedIdx)
	assert.Greater(t, renamePromptIdx, renameEntryIdx)

	_, statErr := os.Stat(filepath.Join(dir, "2.jpg"))
	assert.NoError(t, statErr)
}

func TestRunWithErrorsProceedAndRename(t *testing.T) {
	dir := createTempDirWithFiles(t, []string{"bad.jpg", "0.jpg", "2.jpg"})
	cfg := runConfig{
		dir:             dir,
		ignoreMajor:     true,
		ignoreMinorZero: true,
		renumber:        true,
		appendFrom:      -1,
		appendOnto:      -1,
	}

	var out bytes.Buffer
	err := run(cfg, bufio.NewReader(strings.NewReader("y\ny\n")), &out)
	require.NoError(t, err)

	output := out.String()
	assert.Contains(t, output, "Errors were found. Proceed? (y/N): ")
	assert.Contains(t, output, "2.jpg => 1.jpg")
	assert.Contains(t, output, "Rename files? (y/n): ")

	_, errOld := os.Stat(filepath.Join(dir, "2.jpg"))
	assert.True(t, os.IsNotExist(errOld))
	_, errNew := os.Stat(filepath.Join(dir, "1.jpg"))
	assert.NoError(t, errNew)
}

func TestRunWithoutErrorsSkipsProceedPrompt(t *testing.T) {
	dir := createTempDirWithFiles(t, []string{"0.jpg", "2.jpg"})
	cfg := runConfig{
		dir:             dir,
		ignoreMajor:     true,
		ignoreMinorZero: true,
		renumber:        true,
		appendFrom:      -1,
		appendOnto:      -1,
	}

	var out bytes.Buffer
	err := run(cfg, bufio.NewReader(strings.NewReader("n\n")), &out)
	require.NoError(t, err)

	output := out.String()
	assert.Contains(t, output, "No errors found")
	assert.NotContains(t, output, "Errors were found. Proceed?")
	assert.Contains(t, output, "Proposed renames:")
	assert.Contains(t, output, "2.jpg => 1.jpg")
	assert.Contains(t, output, "Rename files? (y/n): ")
}

func TestRunWithErrorsNoActionsDoesNotPrompt(t *testing.T) {
	dir := createTempDirWithFiles(t, []string{"bad.jpg", "0.jpg", "2.jpg"})
	cfg := runConfig{
		dir:             dir,
		ignoreMajor:     true,
		ignoreMinorZero: true,
		renumber:        false,
		appendFrom:      -1,
		appendOnto:      -1,
	}

	var out bytes.Buffer
	err := run(cfg, bufio.NewReader(strings.NewReader("")), &out)
	require.NoError(t, err)

	output := out.String()
	assert.Contains(t, output, `"bad.jpg": bad filename: bad.jpg`)
	assert.NotContains(t, output, "Errors were found. Proceed?")
	assert.NotContains(t, output, "Proposed renames")
}

func TestRunWithErrorsAppend(t *testing.T) {
	dir := createTempDirWithFiles(t, []string{"bad.jpg", "1.jpg", "2.jpg"})
	cfg := runConfig{
		dir:             dir,
		ignoreMajor:     true,
		ignoreMinorZero: true,
		renumber:        false,
		appendFrom:      2,
		appendOnto:      1,
	}

	// Default no stops before showing proposed append renames
	var outDecline bytes.Buffer
	err := run(cfg, bufio.NewReader(strings.NewReader("\n")), &outDecline)
	require.NoError(t, err)
	assert.Contains(t, outDecline.String(), `"bad.jpg": bad filename: bad.jpg`)
	assert.Contains(t, outDecline.String(), "Errors were found. Proceed? (y/N): ")
	assert.NotContains(t, outDecline.String(), "Proposed append")

	// Proceeding shows proposed append renames
	var outProceed bytes.Buffer
	err = run(cfg, bufio.NewReader(strings.NewReader("y\nn\n")), &outProceed)
	require.NoError(t, err)
	assert.Contains(t, outProceed.String(), "Errors were found. Proceed? (y/N): ")
	assert.Contains(t, outProceed.String(), "Proposed append from 2 onto 1:")
	assert.Contains(t, outProceed.String(), "2.jpg => 1-1.jpg")
}
