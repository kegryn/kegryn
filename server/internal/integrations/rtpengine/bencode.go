package rtpengine

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
)

func encodeBencode(value any) ([]byte, error) {
	var out bytes.Buffer

	if err := writeBencode(&out, value); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

func writeBencode(out *bytes.Buffer, value any) error {
	switch v := value.(type) {
	case string:
		writeBencodeBytes(out, []byte(v))

	case []byte:
		writeBencodeBytes(out, v)

	case int:
		out.WriteByte('i')
		out.WriteString(strconv.Itoa(v))
		out.WriteByte('e')

	case int64:
		out.WriteByte('i')
		out.WriteString(strconv.FormatInt(v, 10))
		out.WriteByte('e')

	case bool:
		if v {
			out.WriteString("i1e")
		} else {
			out.WriteString("i0e")
		}

	case []any:
		out.WriteByte('l')
		for _, item := range v {
			if err := writeBencode(out, item); err != nil {
				return err
			}
		}
		out.WriteByte('e')

	case map[string]any:
		out.WriteByte('d')

		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)

		for _, key := range keys {
			writeBencodeBytes(out, []byte(key))
			if err := writeBencode(out, v[key]); err != nil {
				return err
			}
		}

		out.WriteByte('e')

	default:
		return fmt.Errorf("rtpengine: unsupported bencode value %T", value)
	}

	return nil
}

func writeBencodeBytes(out *bytes.Buffer, value []byte) {
	out.WriteString(strconv.Itoa(len(value)))
	out.WriteByte(':')
	out.Write(value)
}

func decodeBencode(data []byte) (any, error) {
	decoder := bencodeDecoder{data: data}

	value, err := decoder.readValue(0)
	if err != nil {
		return nil, err
	}
	if decoder.pos != len(data) {
		return nil, fmt.Errorf("%w: trailing bencode data", ErrInvalidResponse)
	}

	return value, nil
}

type bencodeDecoder struct {
	data []byte
	pos  int
}

func (d *bencodeDecoder) readValue(depth int) (any, error) {
	if depth > 64 || d.pos >= len(d.data) {
		return nil, fmt.Errorf("%w: unexpected end or excessive nesting", ErrInvalidResponse)
	}

	switch d.data[d.pos] {
	case 'i':
		return d.readInteger()
	case 'l':
		return d.readList(depth + 1)
	case 'd':
		return d.readDictionary(depth + 1)
	default:
		return d.readBytes()
	}
}

func (d *bencodeDecoder) readInteger() (int64, error) {
	d.pos++

	end := bytes.IndexByte(d.data[d.pos:], 'e')
	if end < 0 {
		return 0, fmt.Errorf("%w: unterminated integer", ErrInvalidResponse)
	}

	raw := d.data[d.pos : d.pos+end]
	if len(raw) == 0 {
		return 0, fmt.Errorf("%w: empty integer", ErrInvalidResponse)
	}

	value, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: malformed integer", ErrInvalidResponse)
	}

	d.pos += end + 1

	return value, nil
}

func (d *bencodeDecoder) readBytes() (string, error) {
	colon := bytes.IndexByte(d.data[d.pos:], ':')
	if colon < 0 {
		return "", fmt.Errorf("%w: malformed byte string", ErrInvalidResponse)
	}

	rawLength := d.data[d.pos : d.pos+colon]
	length, err := strconv.Atoi(string(rawLength))
	if err != nil || length < 0 {
		return "", fmt.Errorf("%w: invalid byte string length", ErrInvalidResponse)
	}

	start := d.pos + colon + 1
	end := start + length
	if end > len(d.data) {
		return "", fmt.Errorf("%w: truncated byte string", ErrInvalidResponse)
	}

	d.pos = end

	return string(d.data[start:end]), nil
}

func (d *bencodeDecoder) readList(depth int) ([]any, error) {
	d.pos++

	var values []any
	for {
		if d.pos >= len(d.data) {
			return nil, fmt.Errorf("%w: unterminated list", ErrInvalidResponse)
		}
		if d.data[d.pos] == 'e' {
			d.pos++
			return values, nil
		}

		value, err := d.readValue(depth)
		if err != nil {
			return nil, err
		}

		values = append(values, value)
	}
}

func (d *bencodeDecoder) readDictionary(depth int) (map[string]any, error) {
	d.pos++

	values := make(map[string]any)
	for {
		if d.pos >= len(d.data) {
			return nil, fmt.Errorf("%w: unterminated dictionary", ErrInvalidResponse)
		}
		if d.data[d.pos] == 'e' {
			d.pos++
			return values, nil
		}

		key, err := d.readBytes()
		if err != nil {
			return nil, err
		}

		value, err := d.readValue(depth)
		if err != nil {
			return nil, err
		}

		values[key] = value
	}
}
