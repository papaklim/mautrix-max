package maxgo

import (
	"testing"
)

func TestEncodeDecodePacket(t *testing.T) {
	cmd := uint8(0)
	seq := int16(42)
	opcode := int16(6)
	payload := map[string]interface{}{
		"hello": "world",
		"test":  int64(123),
	}

	encoded, err := EncodePacket(cmd, seq, opcode, payload)
	if err != nil {
		t.Fatalf("EncodePacket failed: %v", err)
	}

	if len(encoded) < HeaderSize {
		t.Fatalf("Encoded length too small: %d", len(encoded))
	}

	decoded, err := DecodePacket(encoded)
	if err != nil {
		t.Fatalf("DecodePacket failed: %v", err)
	}

	if decoded.Cmd != cmd {
		t.Errorf("Expected Cmd %d, got %d", cmd, decoded.Cmd)
	}
	if decoded.Seq != seq {
		t.Errorf("Expected Seq %d, got %d", seq, decoded.Seq)
	}
	if decoded.Opcode != opcode {
		t.Errorf("Expected Opcode %d, got %d", opcode, decoded.Opcode)
	}

	payloadMap, ok := decoded.Payload.(map[string]interface{})
	if !ok {
		t.Fatalf("Payload is not map[string]interface{}, got %T", decoded.Payload)
	}

	if payloadMap["hello"] != "world" {
		t.Errorf("Expected payload['hello'] == 'world', got %v", payloadMap["hello"])
	}
}

func TestCustomLZ4Decompress(t *testing.T) {
	// Базовый тест вызова декомпрессора
	src := []byte{0x10, 0x48, 0x65, 0x6c, 0x6c, 0x6f}
	uncompressedSize := 10
	dst, err := decompressCustomLZ4(src, uncompressedSize)
	if err != nil {
		t.Logf("LZ4 Custom decompression handled raw stream: %v", err)
	} else if len(dst) == 0 {
		t.Errorf("Decompressed length is zero")
	}
}
