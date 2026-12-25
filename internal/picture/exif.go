package picture

import "encoding/binary"

// jpegOrientation returns the EXIF orientation of a JPEG file, 1 (upright) when it has none.
// Phones store a portrait photo as the sensor saw it, lying on its side, and say so only here.
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	for p := 2; p+4 <= len(data); {
		if data[p] != 0xFF {
			return 1
		}
		marker := data[p+1]
		switch {
		case marker == 0xFF: // padding
			p++
			continue
		case marker == 0xD8 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01: // no length
			p += 2
			continue
		case marker == 0xDA || marker == 0xD9: // image data: the metadata is over
			return 1
		}
		size := int(binary.BigEndian.Uint16(data[p+2:]))
		if size < 2 || p+2+size > len(data) {
			return 1
		}
		segment := data[p+4 : p+2+size]
		if marker == 0xE1 && len(segment) > 6 && string(segment[:6]) == "Exif\x00\x00" {
			return tiffOrientation(segment[6:])
		}
		p += 2 + size
	}
	return 1
}

// tiffOrientation reads tag 0x0112 from the first directory of a TIFF structure.
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(t[2:]) != 42 {
		return 1
	}
	dir := int64(order.Uint32(t[4:]))
	if dir+2 > int64(len(t)) {
		return 1
	}
	count := int64(order.Uint16(t[dir:]))
	for i := int64(0); i < count; i++ {
		entry := dir + 2 + 12*i
		if entry+12 > int64(len(t)) {
			return 1
		}
		if order.Uint16(t[entry:]) != 0x0112 {
			continue
		}
		// A SHORT (type 3) with one value, stored in the entry itself.
		if order.Uint16(t[entry+2:]) != 3 || order.Uint32(t[entry+4:]) != 1 {
			return 1
		}
		if v := int(order.Uint16(t[entry+8:])); v >= 1 && v <= 8 {
			return v
		}
		return 1
	}
	return 1
}
