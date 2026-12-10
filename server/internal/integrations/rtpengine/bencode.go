package rtpengine

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"sort"
	"strconv"
)

func encodeRequest(command Command, params map[string]BencodeValue) ([]byte, string, error) {
	if command == "" {
		return nil, "", fmt.Errorf("RTPEngine command is required")
	}
	payload := make(map[string]BencodeValue, len(params)+1)
	for key, value := range params {
		payload[key] = value
	}
	payload["command"] = bencodeString(string(command))
	body, err := bencode(bencodeDictionary(payload))
	if err != nil {
		return nil, "", fmt.Errorf("encode RTPEngine request: %w", err)
	}
	cookie, err := newCookie()
	if err != nil {
		return nil, "", fmt.Errorf("generate RTPEngine cookie: %w", err)
	}
	return append([]byte(cookie+" "), body...), cookie, nil
}

func decodeResponse(packet []byte, cookie string) (Response, error) {
	responseCookie, responseBody, ok := bytes.Cut(packet, []byte(" "))
	if !ok || string(responseCookie) != cookie {
		return Response{}, fmt.Errorf("invalid RTPEngine response cookie")
	}
	values, err := bdecodeMap(responseBody)
	if err != nil {
		return Response{}, fmt.Errorf("decode RTPEngine response: %w", err)
	}
	response := Response{Result: stringValue(values["result"]), Error: stringValue(values["error-reason"]), Data: values}
	if !response.OK() {
		return response, fmt.Errorf("RTPEngine request failed: %s", response.Error)
	}
	return response, nil
}

func newCookie() (string, error) {
	var value [12]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", value), nil
}

func bencode(value BencodeValue) ([]byte, error) {
	var buf bytes.Buffer
	if err := encodeValue(&buf, value); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodeValue(buf *bytes.Buffer, value BencodeValue) error {
	switch value.Kind {
	case BencodeBytes:
		fmt.Fprintf(buf, "%d:", len(value.Bytes))
		_, _ = buf.Write(value.Bytes)
	case BencodeInteger:
		fmt.Fprintf(buf, "i%de", value.Integer)
	case BencodeList:
		buf.WriteByte('l')
		for _, item := range value.List {
			if err := encodeValue(buf, item); err != nil {
				return err
			}
		}
		buf.WriteByte('e')
	case BencodeDictionary:
		buf.WriteByte('d')
		keys := make([]string, 0, len(value.Dictionary))
		for key := range value.Dictionary {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if err := encodeValue(buf, bencodeString(key)); err != nil {
				return err
			}
			if err := encodeValue(buf, value.Dictionary[key]); err != nil {
				return err
			}
		}
		buf.WriteByte('e')
	default:
		return fmt.Errorf("unsupported bencode kind %d", value.Kind)
	}
	return nil
}

func bdecodeMap(data []byte) (map[string]BencodeValue, error) {
	value, offset, err := decodeValue(data, 0)
	if err != nil {
		return nil, err
	}
	if offset != len(data) {
		return nil, fmt.Errorf("trailing data after bencode value")
	}
	if value.Kind != BencodeDictionary {
		return nil, fmt.Errorf("RTPEngine response is not a dictionary")
	}
	return value.Dictionary, nil
}

func decodeValue(data []byte, offset int) (BencodeValue, int, error) {
	if offset >= len(data) {
		return BencodeValue{}, offset, fmt.Errorf("truncated bencode value")
	}
	switch data[offset] {
	case 'd':
		offset++
		result := make(map[string]BencodeValue)
		for offset < len(data) && data[offset] != 'e' {
			key, next, err := decodeValue(data, offset)
			if err != nil {
				return BencodeValue{}, offset, err
			}
			if key.Kind != BencodeBytes {
				return BencodeValue{}, offset, fmt.Errorf("bencode dictionary key is not a string")
			}
			value, next, err := decodeValue(data, next)
			if err != nil {
				return BencodeValue{}, offset, err
			}
			result[string(key.Bytes)] = value
			offset = next
		}
		if offset >= len(data) {
			return BencodeValue{}, offset, fmt.Errorf("unterminated bencode dictionary")
		}
		return bencodeDictionary(result), offset + 1, nil
	case 'l':
		offset++
		var result []BencodeValue
		for offset < len(data) && data[offset] != 'e' {
			value, next, err := decodeValue(data, offset)
			if err != nil {
				return BencodeValue{}, offset, err
			}
			result = append(result, value)
			offset = next
		}
		if offset >= len(data) {
			return BencodeValue{}, offset, fmt.Errorf("unterminated bencode list")
		}
		return bencodeList(result), offset + 1, nil
	case 'i':
		end := bytes.IndexByte(data[offset+1:], 'e')
		if end < 0 {
			return BencodeValue{}, offset, fmt.Errorf("unterminated bencode integer")
		}
		end += offset + 1
		value, err := strconv.ParseInt(string(data[offset+1:end]), 10, 64)
		if err != nil {
			return BencodeValue{}, offset, fmt.Errorf("invalid bencode integer: %w", err)
		}
		return bencodeInteger(value), end + 1, nil
	default:
		colon := bytes.IndexByte(data[offset:], ':')
		if colon < 1 {
			return BencodeValue{}, offset, fmt.Errorf("invalid bencode string")
		}
		colon += offset
		length, err := strconv.Atoi(string(data[offset:colon]))
		if err != nil || length < 0 {
			return BencodeValue{}, offset, fmt.Errorf("invalid bencode string length")
		}
		start := colon + 1
		end := start + length
		if end > len(data) {
			return BencodeValue{}, offset, fmt.Errorf("truncated bencode string")
		}
		return bencodeBytes(data[start:end]), end, nil
	}
}

func stringValue(value BencodeValue) string { return value.String() }
