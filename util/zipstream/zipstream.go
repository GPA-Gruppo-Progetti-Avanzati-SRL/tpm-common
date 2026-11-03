package zipstream

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
)

type ZipStream interface {
	Close() error
	Dispose() error
	Bytes() []byte
	Add(fn string, fbody []byte) error
	CloseAndSave(fn string) error
	IsEmpty() bool
	Size() int
}

type zipStreamImpl struct {
	numberOfItems int
	siz           int
	writer        *zip.Writer
}

func (zs *zipStreamImpl) IsEmpty() bool {
	return zs.numberOfItems == 0

}

func (zs *zipStreamImpl) Size() int {
	return zs.siz
}

func (zs *zipStreamImpl) Dispose() error {
	err := zs.Close()
	return err
}

func (zs *zipStreamImpl) Close() error {

	var err error
	if zs.writer != nil {
		log.Trace().Msg("closing zip stream writer")
		err = zs.writer.Close()
		zs.writer = nil
	}

	return err
}

func (zs *zipStreamImpl) entryModePerm(fn string) fs.FileMode {
	// Stamp a regular-file mode on each entry. Executable scripts (.sh) get
	// 0755; everything else 0644. Previously every entry was stamped
	// fs.ModePerm (0777), which made extracted files look executable.
	modePerm := fs.FileMode(0644)
	if strings.HasSuffix(strings.ToLower(fn), ".sh") {
		modePerm = 0755
	}

	return modePerm
}

func (zs *zipStreamImpl) addToStream(fn string, fbody []byte) error {

	size := len(fbody)
	fh := &zip.FileHeader{
		Name:               fn,
		UncompressedSize64: uint64(size),
	}
	fh.Modified = time.Now()

	fh.SetMode(zs.entryModePerm(fn))
	fh.Method = zip.Deflate

	f, err := zs.writer.CreateHeader(fh)
	if err != nil {
		return err
	}

	n, err := f.Write(fbody)
	if err != nil {
		return err
	}

	zs.siz += n
	zs.numberOfItems++
	return nil
}

const (
	MemZipStream  = "mem"
	DiskZipStream = "disk"
)

func NewZipStream(streamType string, diskFolderName string) (ZipStream, error) {

	log.Trace().Str("stream-type", streamType).Str("folder", diskFolderName).Msg("new zip stream instance")

	var zs ZipStream
	switch streamType {
	case MemZipStream:
		zs = &memoryZipStreamImpl{buffer: new(bytes.Buffer)}
	case DiskZipStream:
		zs = &fileZipStreamImpl{rootFolder: diskFolderName}
	default:
		return nil, fmt.Errorf("NewZipStream: unrecognized streamType param %s", streamType)
	}

	return zs, nil
}
