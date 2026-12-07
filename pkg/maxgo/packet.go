package maxgo

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"

	"github.com/vmihailenco/msgpack/v5"
)




func init() {
	// MAX использует Extension Type 1 для всех ID и временных меток.
	// Данные внутри ext — это msgpack-кодированные int32/int64 значения.
	msgpack.RegisterExt(1, (*MaxExtValue)(nil))
}

// MaxExtValue представляет значение ext type 1 в протоколе MAX.
// Используется для ID пользователей, чатов, сообщений и временных меток.
type MaxExtValue struct {
	Value int64
}

// NewMaxID создаёт MaxExtValue из int64 ID.
func NewMaxID(id int64) *MaxExtValue {
	return &MaxExtValue{Value: id}
}

func (v *MaxExtValue) MarshalMsgpack() ([]byte, error) {
	// MAX кодирует данные внутри ext как msgpack int32/int64.
	// Если значение помещается в int32 — используем int32 (соответствует wire format).
	if v.Value >= -2147483648 && v.Value <= 2147483647 {
		return msgpack.Marshal(int32(v.Value))
	}
	return msgpack.Marshal(v.Value)
}

func (v *MaxExtValue) UnmarshalMsgpack(b []byte) error {
	// Если байты пустые
	if len(b) == 0 {
		v.Value = 0
		return nil
	}
	// Пробуем распарсить как msgpack number
	var raw int64
	dec := msgpack.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&raw); err == nil {
		v.Value = raw
		return nil
	}
	// Fallback: простейшая интерпретация сырых бинарных байт в BigEndian
	switch len(b) {
	case 8:
		v.Value = int64(binary.BigEndian.Uint64(b))
	case 4:
		v.Value = int64(int32(binary.BigEndian.Uint32(b)))
	case 2:
		v.Value = int64(int16(binary.BigEndian.Uint16(b)))
	case 1:
		v.Value = int64(int8(b[0]))
	default:
		v.Value = 0
	}
	return nil
}



const HeaderSize = 10
const ProtoVersion = 10 // 0x0A

// Packet представляет собой раскодированный пакет MAX протокола.
type Packet struct {
	Version uint8
	Cmd     uint8
	Seq     int16
	Opcode  int16
	Flags   uint8
	Len     uint32
	Payload interface{}
}

// EncodePacket упаковывает заголовок (10 байт) и payload (MessagePack) в единый бинарный срез.
func EncodePacket(cmd uint8, seq int16, opcode int16, payload interface{}) ([]byte, error) {
	var payloadBytes []byte
	var err error

	if payload != nil {
		payloadBytes, err = msgpack.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal payload with msgpack: %w", err)
		}
	}

	payloadLen := uint32(len(payloadBytes))
	packet := make([]byte, HeaderSize+payloadLen)

	packet[0] = ProtoVersion
	packet[1] = cmd
	binary.BigEndian.PutUint16(packet[2:4], uint16(seq))
	binary.BigEndian.PutUint16(packet[4:6], uint16(opcode))
	packet[6] = 0 // Flags (без LZ4 сжатия для исходящих команд)

	// 24-bit uint (3 байта) для Payload Length
	packet[7] = byte((payloadLen >> 16) & 0xFF)
	packet[8] = byte((payloadLen >> 8) & 0xFF)
	packet[9] = byte(payloadLen & 0xFF)

	if payloadLen > 0 {
		copy(packet[HeaderSize:], payloadBytes)
	}

	return packet, nil
}

// DecodePacket распаковывает 10-байтовый заголовок и декомпрессирует LZ4/MessagePack payload.
func DecodePacket(data []byte) (*Packet, error) {
	if len(data) < HeaderSize {
		return nil, fmt.Errorf("packet too short: got %d bytes, expected at least %d", len(data), HeaderSize)
	}

	version := data[0]
	cmd := data[1]
	seq := int16(binary.BigEndian.Uint16(data[2:4]))
	opcode := int16(binary.BigEndian.Uint16(data[4:6]))
	flags := data[6]

	payloadLen := (uint32(data[7]) << 16) | (uint32(data[8]) << 8) | uint32(data[9])

	pkt := &Packet{
		Version: version,
		Cmd:     cmd,
		Seq:     seq,
		Opcode:  opcode,
		Flags:   flags,
		Len:     payloadLen,
	}

	if payloadLen > 0 && len(data) >= HeaderSize+int(payloadLen) {
		payloadData := data[HeaderSize : HeaderSize+payloadLen]

		if flags > 0 {
			// Логируем первые байты для диагностики формата сжатия
			prefix16 := payloadData
			if len(prefix16) > 16 {
				prefix16 = payloadData[:16]
			}
			log.Printf(" [LZ4 Input] Opcode=%d Flags=%d payloadLen=%d firstBytes=%v", pkt.Opcode, flags, payloadLen, prefix16)

			decompressedSize := int(payloadLen) * max(int(flags), 4)
			decompressed, err := DecompressLZ4(payloadData, decompressedSize)
			if err != nil {
				return pkt, fmt.Errorf("lz4 decompress error: %w", err)
			}
			// Логируем результат декомпрессии
			out16 := decompressed
			if len(out16) > 16 {
				out16 = decompressed[:16]
			}
			log.Printf(" [LZ4 Output] decompressedLen=%d firstBytes=%v", len(decompressed), out16)
			payloadData = decompressed
		}

		dec := msgpack.NewDecoder(bytes.NewReader(payloadData))
		dec.SetCustomStructTag("msgpack")
		val, err := DecodeAnyMsgpack(dec)
		if err != nil {
			log.Printf(" [MsgPack Decode Fail] Opcode=%d Cmd=%d Flags=%d payloadLen=%d err=%v rawBytes=%v", pkt.Opcode, pkt.Cmd, flags, len(payloadData), err, payloadData)
			pkt.Payload = map[string]interface{}{"raw_bytes": payloadData, "error": err.Error()}
		} else {
			pkt.Payload = val
		}
	}

	return pkt, nil
}

// DecodeAnyMsgpack гибок к любым типам ключей в словарях (включая Extension Type 1 / MaxExtValue ключи).
func DecodeAnyMsgpack(dec *msgpack.Decoder) (interface{}, error) {
	code, err := dec.PeekCode()
	if err != nil {
		return nil, err
	}

	isMap := (code >= 0x80 && code <= 0x8f) || code == 0xde || code == 0xdf
	if isMap {
		mapLen, err := dec.DecodeMapLen()
		if err != nil {
			return nil, err
		}
		res := make(map[string]interface{}, mapLen)
		for i := 0; i < mapLen; i++ {
			k, err := DecodeAnyMsgpack(dec)
			if err != nil {
				return nil, err
			}
			v, err := DecodeAnyMsgpack(dec)
			if err != nil {
				return nil, err
			}
			res[convertKeyToString(k)] = v
		}
		return res, nil
	}

	isArray := (code >= 0x90 && code <= 0x9f) || code == 0xdc || code == 0xdd
	if isArray {
		arrLen, err := dec.DecodeArrayLen()
		if err != nil {
			return nil, err
		}
		res := make([]interface{}, arrLen)
		for i := 0; i < arrLen; i++ {
			v, err := DecodeAnyMsgpack(dec)
			if err != nil {
				return nil, err
			}
			res[i] = v
		}
		return res, nil
	}


	return dec.DecodeInterface()
}

func convertKeyToString(k interface{}) string {
	switch v := k.(type) {
	case string:
		return v
	case *MaxExtValue:
		if v != nil {
			return fmt.Sprintf("%d", v.Value)
		}
		return ""
	case int64:
		return fmt.Sprintf("%d", v)
	case int:
		return fmt.Sprintf("%d", v)
	case uint64:
		return fmt.Sprintf("%d", v)
	default:
		return fmt.Sprintf("%v", v)
	}
}


// NormalizeMsgpackVal рекурсивно преобразует map[interface{}]interface{} в map[string]interface{},
// правильно приводя MaxExtValue и другие ключи к строкам.
func NormalizeMsgpackVal(val interface{}) interface{} {
	switch v := val.(type) {
	case map[interface{}]interface{}:
		m := make(map[string]interface{}, len(v))
		for k, item := range v {
			strKey := ""
			switch keyObj := k.(type) {
			case string:
				strKey = keyObj
			case *MaxExtValue:
				if keyObj != nil {
					strKey = fmt.Sprintf("%d", keyObj.Value)
				}
			case int64:
				strKey = fmt.Sprintf("%d", keyObj)
			case int:
				strKey = fmt.Sprintf("%d", keyObj)
			default:
				strKey = fmt.Sprintf("%v", keyObj)
			}
			m[strKey] = NormalizeMsgpackVal(item)
		}
		return m
	case map[string]interface{}:
		m := make(map[string]interface{}, len(v))
		for k, item := range v {
			m[k] = NormalizeMsgpackVal(item)
		}
		return m
	case []interface{}:
		slice := make([]interface{}, len(v))
		for i, item := range v {
			slice[i] = NormalizeMsgpackVal(item)
		}
		return slice
	default:
		return val
	}
}
