package nsp

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func buildPFS0(files map[string][]byte) []byte {
	var buf bytes.Buffer

	names := make([]string, 0, len(files))
	datas := make([][]byte, 0, len(files))
	for n, d := range files {
		names = append(names, n)
		datas = append(datas, d)
	}

	var strTable bytes.Buffer
	strOffsets := make([]uint32, len(names))
	for i, name := range names {
		strOffsets[i] = uint32(strTable.Len())
		strTable.WriteString(name)
		strTable.WriteByte(0)
	}
	for strTable.Len()%4 != 0 {
		strTable.WriteByte(0)
	}

	binary.Write(&buf, binary.LittleEndian, [4]byte{'P', 'F', 'S', '0'})
	binary.Write(&buf, binary.LittleEndian, uint32(len(files)))
	binary.Write(&buf, binary.LittleEndian, uint32(strTable.Len()))
	binary.Write(&buf, binary.LittleEndian, uint32(0))

	var dataOffset uint64
	for i := range names {
		binary.Write(&buf, binary.LittleEndian, dataOffset)
		binary.Write(&buf, binary.LittleEndian, uint64(len(datas[i])))
		binary.Write(&buf, binary.LittleEndian, strOffsets[i])
		binary.Write(&buf, binary.LittleEndian, uint32(0))
		dataOffset += uint64(len(datas[i]))
	}

	buf.Write(strTable.Bytes())

	for _, d := range datas {
		buf.Write(d)
	}

	return buf.Bytes()
}

func buildTicket(titleID [8]byte) []byte {
	tik := make([]byte, 0x2B0)
	binary.LittleEndian.PutUint32(tik[0:4], 0x10004) // RSA_2048_SHA256
	copy(tik[0x2A0:], titleID[:])
	return tik
}

func buildCNMTNCA(titleID uint64, version uint32, metaType uint8) []byte {
	var cnmtData bytes.Buffer
	binary.Write(&cnmtData, binary.LittleEndian, titleID)
	binary.Write(&cnmtData, binary.LittleEndian, version)
	cnmtData.WriteByte(metaType)
	cnmtData.WriteByte(0)                                       // reserved
	binary.Write(&cnmtData, binary.LittleEndian, uint16(0))     // extended header size
	binary.Write(&cnmtData, binary.LittleEndian, uint16(0))     // content count
	binary.Write(&cnmtData, binary.LittleEndian, uint16(0))     // content meta count
	binary.Write(&cnmtData, binary.LittleEndian, uint32(0))     // padding

	innerPFS0 := buildPFS0(map[string][]byte{
		"Application_0100abcdef012000.cnmt": cnmtData.Bytes(),
	})

	// Simulate NCA: 0xC00 bytes of header (garbage) + PFS0 section
	nca := make([]byte, 0xC00+len(innerPFS0))
	copy(nca[0xC00:], innerPFS0)
	return nca
}

func TestParseMetadata(t *testing.T) {
	titleIDBytes := [8]byte{0x01, 0x00, 0xAB, 0xCD, 0xEF, 0x01, 0x20, 0x00}
	titleIDU64 := uint64(0x002001EFCDAB0001)
	var titleIDLE [8]byte
	binary.LittleEndian.PutUint64(titleIDLE[:], titleIDU64)

	tik := buildTicket(titleIDBytes)
	cnmtNCA := buildCNMTNCA(titleIDU64, 65536, 0x80)

	nspData := buildPFS0(map[string][]byte{
		"0100abcdef012000000000000000000.tik":      tik,
		"abcdef0123456789abcdef0123456789.cnmt.nca": cnmtNCA,
	})

	dir := t.TempDir()
	nspPath := filepath.Join(dir, "test.nsp")
	if err := os.WriteFile(nspPath, nspData, 0644); err != nil {
		t.Fatal(err)
	}

	meta, err := ParseMetadata(nspPath)
	if err != nil {
		t.Fatalf("ParseMetadata failed: %v", err)
	}

	expectedTID := "0100ABCDEF012000"
	if meta.TitleID != expectedTID {
		t.Errorf("TitleID = %q, want %q", meta.TitleID, expectedTID)
	}
	if meta.Version != 65536 {
		t.Errorf("Version = %d, want 65536", meta.Version)
	}
	if meta.Type != 0x80 {
		t.Errorf("Type = %d, want 0x80", meta.Type)
	}
}

func TestParseMetadataNoTicket(t *testing.T) {
	titleIDU64 := uint64(0x002001EFCDAB0001)
	cnmtNCA := buildCNMTNCA(titleIDU64, 131072, 0x81)

	nspData := buildPFS0(map[string][]byte{
		"abcdef0123456789abcdef0123456789.cnmt.nca": cnmtNCA,
	})

	dir := t.TempDir()
	nspPath := filepath.Join(dir, "test.nsp")
	if err := os.WriteFile(nspPath, nspData, 0644); err != nil {
		t.Fatal(err)
	}

	meta, err := ParseMetadata(nspPath)
	if err != nil {
		t.Fatalf("ParseMetadata failed: %v", err)
	}

	if meta.TitleID != "002001EFCDAB0001" {
		t.Errorf("TitleID = %q, want 002001EFCDAB0001", meta.TitleID)
	}
	if meta.Version != 131072 {
		t.Errorf("Version = %d, want 131072", meta.Version)
	}
}
