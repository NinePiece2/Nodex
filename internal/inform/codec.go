package inform

import (
	"bytes"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/golang/snappy"
)

const (
	headerSize     = 40
	maxPayloadSize = 4 << 20
	maxPacketSize  = maxPayloadSize + gcmTagSize
	flagEncrypted  = 0x01
	flagZlib       = 0x02
	flagSnappy     = 0x04
	flagGCM        = 0x08
	packetVersion  = 1
	payloadVersion = 1
	gcmNonceSize   = 16
	gcmTagSize     = 16
)

var packetMagic = [4]byte{'T', 'N', 'B', 'U'}

type PacketInfo struct {
	MAC   [6]byte
	Flags uint16
}

func Encode(payload, mac, key []byte) ([]byte, error) {
	if len(mac) != 6 {
		return nil, errors.New("device MAC must be 6 bytes")
	}
	if len(key) != 16 {
		return nil, errors.New("AES-128 key must be 16 bytes")
	}
	if len(payload) > maxPayloadSize {
		return nil, errors.New("payload exceeds maximum size")
	}
	compressed := snappy.Encode(nil, payload)
	if len(compressed) > maxPayloadSize {
		return nil, errors.New("compressed payload exceeds maximum size")
	}

	nonce := make([]byte, gcmNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate packet nonce: %w", err)
	}

	header := make([]byte, headerSize)
	copy(header[:4], packetMagic[:])
	binary.BigEndian.PutUint32(header[4:8], packetVersion)
	copy(header[8:14], mac)
	binary.BigEndian.PutUint16(header[14:16], flagEncrypted|flagSnappy|flagGCM)
	copy(header[16:32], nonce)
	binary.BigEndian.PutUint32(header[32:36], payloadVersion)
	binary.BigEndian.PutUint32(header[36:40], uint32(len(compressed)+gcmTagSize))

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, gcmNonceSize)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}
	ciphertext := gcm.Seal(nil, nonce, compressed, header)
	return append(header, ciphertext...), nil
}

func Decode(packet, key []byte) (PacketInfo, []byte, error) {
	var info PacketInfo
	if len(packet) < headerSize {
		return info, nil, errors.New("packet shorter than TNBU header")
	}
	if !bytes.Equal(packet[:4], packetMagic[:]) {
		return info, nil, errors.New("invalid TNBU packet magic")
	}
	if binary.BigEndian.Uint32(packet[4:8]) != packetVersion {
		return info, nil, errors.New("unsupported TNBU packet version")
	}
	copy(info.MAC[:], packet[8:14])
	info.Flags = binary.BigEndian.Uint16(packet[14:16])
	payloadLen := binary.BigEndian.Uint32(packet[36:40])
	if payloadLen > maxPacketSize || uint64(payloadLen)+headerSize != uint64(len(packet)) {
		return info, nil, errors.New("invalid TNBU payload length")
	}
	if len(key) != 16 {
		return info, nil, errors.New("AES-128 key must be 16 bytes")
	}
	if info.Flags&flagEncrypted == 0 || info.Flags&flagGCM == 0 {
		return info, nil, errors.New("only encrypted AES-GCM TNBU packets are supported")
	}
	if info.Flags&flagSnappy != 0 && info.Flags&flagZlib != 0 {
		return info, nil, errors.New("packet sets conflicting compression flags")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return info, nil, fmt.Errorf("create AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, gcmNonceSize)
	if err != nil {
		return info, nil, fmt.Errorf("create GCM: %w", err)
	}
	compressed, err := gcm.Open(nil, packet[16:32], packet[headerSize:], packet[:headerSize])
	if err != nil {
		return info, nil, fmt.Errorf("authenticate TNBU packet: %w", err)
	}

	var decoded []byte
	switch {
	case info.Flags&flagSnappy != 0:
		decodedLen, err := snappy.DecodedLen(compressed)
		if err != nil {
			return info, nil, fmt.Errorf("read Snappy payload size: %w", err)
		}
		if decodedLen > maxPayloadSize {
			return info, nil, errors.New("decompressed payload exceeds maximum size")
		}
		decoded, err = snappy.Decode(nil, compressed)
		if err != nil {
			return info, nil, fmt.Errorf("decompress Snappy payload: %w", err)
		}
	case info.Flags&flagZlib != 0:
		reader, err := zlib.NewReader(bytes.NewReader(compressed))
		if err != nil {
			return info, nil, fmt.Errorf("open zlib payload: %w", err)
		}
		decoded, err = io.ReadAll(io.LimitReader(reader, maxPayloadSize+1))
		closeErr := reader.Close()
		if err != nil {
			return info, nil, fmt.Errorf("decompress zlib payload: %w", err)
		}
		if closeErr != nil {
			return info, nil, fmt.Errorf("close zlib payload: %w", closeErr)
		}
		if len(decoded) > maxPayloadSize {
			return info, nil, errors.New("decompressed payload exceeds maximum size")
		}
	default:
		return info, nil, errors.New("unsupported TNBU compression")
	}
	return info, decoded, nil
}
