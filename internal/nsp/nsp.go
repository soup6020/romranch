package nsp

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

type Metadata struct {
	TitleID string
	Version uint32
	Type    uint8
}

type pfs0Header struct {
	Magic           [4]byte
	FileCount       uint32
	StringTableSize uint32
	Reserved        uint32
}

type pfs0FileEntry struct {
	DataOffset   uint64
	DataSize     uint64
	StringOffset uint32
	Reserved     uint32
}

type fileInfo struct {
	Name       string
	DataOffset uint64
	DataSize   uint64
}

func ParseMetadata(path string) (*Metadata, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	files, dataOffset, err := parsePFS0(f, 0)
	if err != nil {
		return nil, fmt.Errorf("invalid NSP: %w", err)
	}

	var meta Metadata

	for _, fe := range files {
		if strings.HasSuffix(fe.Name, ".tik") {
			if fe.DataSize >= 0x2B0 {
				tid, err := parseTicket(f, dataOffset+int64(fe.DataOffset))
				if err == nil {
					meta.TitleID = tid
				}
			}
			break
		}
	}

	for _, fe := range files {
		if strings.HasSuffix(fe.Name, ".cnmt.nca") {
			cnmtMeta, err := scanCNMT(f, dataOffset+int64(fe.DataOffset), int64(fe.DataSize))
			if err == nil {
				if meta.TitleID == "" {
					meta.TitleID = cnmtMeta.TitleID
				}
				meta.Version = cnmtMeta.Version
				meta.Type = cnmtMeta.Type
			}
			break
		}
	}

	if meta.TitleID == "" {
		return nil, fmt.Errorf("could not determine Title ID")
	}

	return &meta, nil
}

func parsePFS0(r io.ReaderAt, base int64) ([]fileInfo, int64, error) {
	var hdr pfs0Header
	sr := io.NewSectionReader(r, base, 16)
	if err := binary.Read(sr, binary.LittleEndian, &hdr); err != nil {
		return nil, 0, err
	}
	if string(hdr.Magic[:]) != "PFS0" {
		return nil, 0, fmt.Errorf("invalid PFS0 magic: %q", hdr.Magic)
	}
	if hdr.FileCount > 1000 {
		return nil, 0, fmt.Errorf("implausible file count: %d", hdr.FileCount)
	}

	entryStart := base + 16
	entries := make([]pfs0FileEntry, hdr.FileCount)
	for i := uint32(0); i < hdr.FileCount; i++ {
		esr := io.NewSectionReader(r, entryStart+int64(i)*24, 24)
		if err := binary.Read(esr, binary.LittleEndian, &entries[i]); err != nil {
			return nil, 0, fmt.Errorf("reading file entry %d: %w", i, err)
		}
	}

	strTableStart := entryStart + int64(hdr.FileCount)*24
	strTable := make([]byte, hdr.StringTableSize)
	if _, err := r.ReadAt(strTable, strTableStart); err != nil {
		return nil, 0, fmt.Errorf("reading string table: %w", err)
	}

	dataStart := strTableStart + int64(hdr.StringTableSize)

	files := make([]fileInfo, hdr.FileCount)
	for i, e := range entries {
		if int(e.StringOffset) >= len(strTable) {
			return nil, 0, fmt.Errorf("string offset out of bounds for entry %d", i)
		}
		nameEnd := bytes.IndexByte(strTable[e.StringOffset:], 0)
		if nameEnd == -1 {
			nameEnd = len(strTable) - int(e.StringOffset)
		}
		files[i] = fileInfo{
			Name:       string(strTable[e.StringOffset : e.StringOffset+uint32(nameEnd)]),
			DataOffset: e.DataOffset,
			DataSize:   e.DataSize,
		}
	}

	return files, dataStart, nil
}

func parseTicket(r io.ReaderAt, ticketOffset int64) (string, error) {
	rightsID := make([]byte, 16)
	if _, err := r.ReadAt(rightsID, ticketOffset+0x2A0); err != nil {
		return "", err
	}
	allZero := true
	for _, b := range rightsID {
		if b != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		return "", fmt.Errorf("rights ID is all zeros")
	}
	return strings.ToUpper(hex.EncodeToString(rightsID[:8])), nil
}

func scanCNMT(r io.ReaderAt, ncaOffset int64, ncaSize int64) (*Metadata, error) {
	const maxRead = 10 * 1024 * 1024
	if ncaSize > maxRead {
		ncaSize = maxRead
	}
	data := make([]byte, ncaSize)
	n, _ := r.ReadAt(data, ncaOffset)
	data = data[:n]

	magic := []byte("PFS0")

	for i := 0; i <= len(data)-4; i++ {
		if !bytes.Equal(data[i:i+4], magic) {
			continue
		}

		br := bytes.NewReader(data[i:])
		files, innerDataStart, err := parsePFS0(br, 0)
		if err != nil {
			continue
		}

		for _, fe := range files {
			if !strings.HasSuffix(fe.Name, ".cnmt") {
				continue
			}
			start := int(innerDataStart) + int(fe.DataOffset)
			end := start + int(fe.DataSize)
			if start < 0 || end > len(data)-i || end <= start {
				continue
			}
			cnmt := data[i+start : i+end]
			if len(cnmt) < 13 {
				continue
			}
			titleID := binary.LittleEndian.Uint64(cnmt[0:8])
			version := binary.LittleEndian.Uint32(cnmt[8:12])
			metaType := cnmt[12]

			return &Metadata{
				TitleID: fmt.Sprintf("%016X", titleID),
				Version: version,
				Type:    metaType,
			}, nil
		}
	}

	return nil, fmt.Errorf("CNMT not found in NCA")
}
