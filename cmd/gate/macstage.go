package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// The Mac's share is slow per file, not per byte: a copy of the batch's two thousand files (a robocopy of them, with the
// attributes and permissions it asks the share for each, and the Mac's Spotlight and XProtect looking at each that lands)
// passed the two minutes that a copy may take, where one file of the same bytes is written in seconds. So the batch goes to
// the Mac as one tar archive, which cmd/batchrun/run.sh unpacks into a directory of the Mac's own disk, outside the share,
// and the Mac's results come back as one archive too. The archive is written and read here, by archive/tar, so that the gate
// depends on no tar of the machine it runs on (Windows's bsdtar is a part of the system that a machine may not have), and
// writes the same bytes on every host; the Mac's run.sh has tar(1), which every macOS has.

// macBatch names the batch on the share: the directory in\<macBatch> holds the batch's archive and run.sh, and the Mac writes
// its results to out\<macBatch>.tar and a summary to out\<macBatch>.txt (run.sh derives the names from its own directory's).
const macBatch = "gate"

const (
	// macStageArchive is the batch's archive in in\<macBatch>.
	macStageArchive = "stage.tar"
	// macResultsFile is the Mac's results archive, in out\.
	macResultsFile = macBatch + ".tar"
	// macStampFile names, in both archives, the file that holds the batch's stamp (rowStamp): the results carry the stamp that
	// run.sh found in the batch it ran, so that results of another batch are told apart from these.
	macStampFile = "stamp.txt"
	// macResultsDir is the directory of the results archive that holds what each run printed and how it ended.
	macResultsDir = "out"
)

// archiveFileMode is the mode a file of a batch has in the archive. A Windows file has no executable bit to keep, so the files
// that the Mac runs, cmd/batchrun's own binary and the executables under bin/, are named here; every other file is data.
func archiveFileMode(rel string) fs.FileMode {
	if rel == "batchrun" || strings.HasPrefix(rel, "bin/") {
		return 0o755
	}
	return 0o644
}

// archiveEpoch is the modification time of every entry, so that the same batch is the same bytes.
var archiveEpoch = time.Unix(0, 0)

// writeArchive writes the files under each of roots (a file or a directory, relative to dir, in the order given, a directory's
// files in name order) to w as a tar archive: names relative to dir with '/' separators, modes by archiveFileMode.
func writeArchive(w io.Writer, dir string, roots ...string) (int, error) {
	tw := tar.NewWriter(w)
	files := 0
	for _, root := range roots {
		err := filepath.WalkDir(filepath.Join(dir, root), func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			if !entry.Type().IsRegular() {
				return fmt.Errorf("%s is not a regular file, which an archive of a batch holds alone", file)
			}
			rel, err := filepath.Rel(dir, file)
			if err != nil {
				return err
			}
			if err := writeArchiveFile(tw, file, filepath.ToSlash(rel)); err != nil {
				return err
			}
			files++
			return nil
		})
		if err != nil {
			return files, err
		}
	}
	return files, tw.Close()
}

// writeArchiveFile adds a file as the entry name.
func writeArchiveFile(tw *tar.Writer, file, name string) error {
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	header := &tar.Header{
		Typeflag: tar.TypeReg,
		Name:     name,
		Mode:     int64(archiveFileMode(name)),
		Size:     info.Size(),
		ModTime:  archiveEpoch,
		Format:   tar.FormatUSTAR,
	}
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	_, err = io.Copy(tw, in)
	return err
}

// writeArchiveTo writes an archive of the roots under dir to the file at archive, and gives the number of files in it.
func writeArchiveTo(archive, dir string, roots ...string) (int, error) {
	out, err := os.Create(archive)
	if err != nil {
		return 0, err
	}
	buffered := bufio.NewWriter(out)
	files, err := writeArchive(buffered, dir, roots...)
	if err == nil {
		err = buffered.Flush()
	}
	if err != nil {
		out.Close()
		return files, err
	}
	return files, out.Close()
}

// unpackArchive makes the files of a tar archive under dir, with the modes its headers give (so the executables of a batch
// run), and fails on an entry that is not a regular file or that names a place outside dir: the results come from the share.
func unpackArchive(r io.Reader, dir string) error {
	tr := tar.NewReader(r)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := unpackEntry(tr, header, dir); err != nil {
			return err
		}
	}
}

func unpackEntry(r io.Reader, header *tar.Header, dir string) error {
	switch header.Typeflag {
	case tar.TypeDir:
		return nil
	case tar.TypeReg:
	default:
		return fmt.Errorf("the archive entry %s is of type %q, not a regular file", header.Name, header.Typeflag)
	}
	if !filepath.IsLocal(filepath.FromSlash(header.Name)) {
		return fmt.Errorf("the archive entry %s names a place outside the directory it is unpacked into", header.Name)
	}
	file := filepath.Join(dir, filepath.FromSlash(header.Name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fs.FileMode(header.Mode).Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// errStaleResults is the error of results that are of another batch than the one asked about.
var errStaleResults = fmt.Errorf("the results are of another batch (their %s is not this batch's)", macStampFile)

// resultsStamp is the stamp that the results archive carries: the contents of its stamp.txt, without the final newline.
func resultsStamp(results []byte) (string, error) {
	tr := tar.NewReader(bytes.NewReader(results))
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return "", fmt.Errorf("the results hold no %s", macStampFile)
		}
		if err != nil {
			return "", err
		}
		if path.Clean(header.Name) != macStampFile {
			continue
		}
		text, err := io.ReadAll(tr)
		return strings.TrimRight(string(text), "\r\n"), err
	}
}

// unpackResults unpacks the results archive into dir when it is of the batch with the stamp, and fails with errStaleResults,
// before it writes anything, when it is of another: its rows are keyed by the executables' digests alone, so results of an
// older batch would otherwise be replayed for this one.
func unpackResults(results []byte, stamp, dir string) error {
	have, err := resultsStamp(results)
	if err != nil {
		return err
	}
	if have != stamp {
		return errStaleResults
	}
	return unpackArchive(bytes.NewReader(results), dir)
}

// packBatch writes the stamp into the staged batch and the archive of it to archive, and says what it wrote.
func packBatch(label, stage, stamp, archive string) error {
	if err := os.WriteFile(filepath.Join(stage, macStampFile), []byte(stamp+"\n"), 0o644); err != nil {
		return err
	}
	start := time.Now()
	files, err := writeArchiveTo(archive, stage, ".")
	if err != nil {
		return err
	}
	info, err := os.Stat(archive)
	if err != nil {
		return err
	}
	fmt.Printf("%s: the batch is %d files in one archive of %.1f MB, written in %s\n", label, files, float64(info.Size())/(1<<20), time.Since(start).Round(time.Millisecond))
	return nil
}
