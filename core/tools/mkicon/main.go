package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"unicode/utf16"
)

var fullBounds bool

func resizeBilinear(src image.Image, w, h int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	// Crop tightly to the inner rounded square (18%..82%) unless -no-crop is passed
	cropX0 := float64(sb.Min.X) + float64(sw)*0.19
	cropY0 := float64(sb.Min.Y) + float64(sh)*0.19
	cropW := float64(sw) * 0.62
	cropH := float64(sh) * 0.62
	if fullBounds {
		cropX0 = float64(sb.Min.X)
		cropY0 = float64(sb.Min.Y)
		cropW = float64(sw)
		cropH = float64(sh)
	}

	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	rad := float64(w) * 0.22
	for y := 0; y < h; y++ {
		sy := cropY0 + (float64(y)+0.5)*cropH/float64(h) - 0.5
		y0 := int(math.Floor(sy))
		y1 := y0 + 1
		fy := sy - float64(y0)
		if y0 < sb.Min.Y {
			y0 = sb.Min.Y
		}
		if y1 >= sb.Max.Y {
			y1 = sb.Max.Y - 1
		}
		for x := 0; x < w; x++ {
			sx := cropX0 + (float64(x)+0.5)*cropW/float64(w) - 0.5
			x0 := int(math.Floor(sx))
			x1 := x0 + 1
			fx := sx - float64(x0)
			if x0 < sb.Min.X {
				x0 = sb.Min.X
			}
			if x1 >= sb.Max.X {
				x1 = sb.Max.X - 1
			}
			c00 := color.RGBAModel.Convert(src.At(x0, y0)).(color.RGBA)
			c10 := color.RGBAModel.Convert(src.At(x1, y0)).(color.RGBA)
			c01 := color.RGBAModel.Convert(src.At(x0, y1)).(color.RGBA)
			c11 := color.RGBAModel.Convert(src.At(x1, y1)).(color.RGBA)

			lerp := func(a, b, c, d uint8) uint8 {
				top := float64(a)*(1-fx) + float64(b)*fx
				bot := float64(c)*(1-fx) + float64(d)*fx
				v := top*(1-fy) + bot*fy
				if v < 0 {
					return 0
				}
				if v > 255 {
					return 255
				}
				return uint8(v + 0.5)
			}

			// Rounded-rect alpha mask
			alpha := uint8(255)
			dx := 0.0
			dy := 0.0
			if float64(x) < rad {
				dx = rad - float64(x)
			} else if float64(x) > float64(w-1)-rad {
				dx = float64(x) - (float64(w-1) - rad)
			}
			if float64(y) < rad {
				dy = rad - float64(y)
			} else if float64(y) > float64(h-1)-rad {
				dy = float64(y) - (float64(h-1) - rad)
			}
			if dx > 0 && dy > 0 {
				dist := math.Hypot(dx, dy) - rad
				if dist > 1.0 {
					alpha = 0
				} else if dist > -0.5 {
					alpha = uint8(255 * (1.0 - (dist+0.5)/1.5))
				}
			}

			dst.SetRGBA(x, y, color.RGBA{
				R: lerp(c00.R, c10.R, c01.R, c11.R),
				G: lerp(c00.G, c10.G, c01.G, c11.G),
				B: lerp(c00.B, c10.B, c01.B, c11.B),
				A: alpha,
			})
		}
	}
	return dst
}

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func buildICO(pngs [][]byte, sizes []int) []byte {
	var out bytes.Buffer
	// ICONDIR
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(pngs)))

	offset := uint32(6 + 16*len(pngs))
	for i, sz := range sizes {
		wb := byte(sz)
		hb := byte(sz)
		if sz >= 256 {
			wb = 0
			hb = 0
		}
		out.WriteByte(wb)
		out.WriteByte(hb)
		out.WriteByte(0)
		out.WriteByte(0)
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))
		_ = binary.Write(&out, binary.LittleEndian, uint16(32))
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(pngs[i])))
		_ = binary.Write(&out, binary.LittleEndian, offset)
		offset += uint32(len(pngs[i]))
	}
	for _, p := range pngs {
		out.Write(p)
	}
	return out.Bytes()
}

// Pure-Go Windows COFF (.syso) Resource Embedder (RT_ICON, RT_GROUP_ICON, RT_VERSION, RT_MANIFEST)
type rsrcItem struct {
	typeID uint32
	nameID uint32
	langID uint32
	data   []byte
}

func align4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}

func utf16z(s string) []byte {
	u := utf16.Encode([]rune(s))
	u = append(u, 0)
	var b bytes.Buffer
	for _, c := range u {
		_ = binary.Write(&b, binary.LittleEndian, c)
	}
	return b.Bytes()
}

func buildStringEntry(key, val string) []byte {
	var b bytes.Buffer
	kb := utf16z(key)
	vb := utf16z(val)
	vlen := len(utf16.Encode([]rune(val))) + 1
	// Header placeholder
	_ = binary.Write(&b, binary.LittleEndian, uint16(0))
	_ = binary.Write(&b, binary.LittleEndian, uint16(vlen))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1)) // text
	b.Write(kb)
	align4(&b)
	b.Write(vb)
	align4(&b)
	out := b.Bytes()
	binary.LittleEndian.PutUint16(out[0:2], uint16(len(out)))
	return out
}

func buildVersionInfo(desc string) []byte {
	var st bytes.Buffer
	_ = binary.Write(&st, binary.LittleEndian, uint16(0))
	_ = binary.Write(&st, binary.LittleEndian, uint16(0))
	_ = binary.Write(&st, binary.LittleEndian, uint16(1))
	st.Write(utf16z("040904b0"))
	align4(&st)
	pairs := [][2]string{
		{"CompanyName", "BK"},
		{"FileDescription", desc},
		{"FileVersion", "2.0.0.0"},
		{"InternalName", "AMURAN Monitor"},
		{"LegalCopyright", "Copyright (c) 2026 BK. All rights reserved."},
		{"OriginalFilename", "amuran-monitor.exe"},
		{"ProductName", "AMURAN Monitor"},
		{"ProductVersion", "2.0.0.0"},
	}
	for _, p := range pairs {
		st.Write(buildStringEntry(p[0], p[1]))
	}
	stBytes := st.Bytes()
	binary.LittleEndian.PutUint16(stBytes[0:2], uint16(len(stBytes)))

	var sfi bytes.Buffer
	_ = binary.Write(&sfi, binary.LittleEndian, uint16(0))
	_ = binary.Write(&sfi, binary.LittleEndian, uint16(0))
	_ = binary.Write(&sfi, binary.LittleEndian, uint16(1))
	sfi.Write(utf16z("StringFileInfo"))
	align4(&sfi)
	sfi.Write(stBytes)
	sfiBytes := sfi.Bytes()
	binary.LittleEndian.PutUint16(sfiBytes[0:2], uint16(len(sfiBytes)))

	var vfi bytes.Buffer
	_ = binary.Write(&vfi, binary.LittleEndian, uint16(0))
	_ = binary.Write(&vfi, binary.LittleEndian, uint16(0))
	_ = binary.Write(&vfi, binary.LittleEndian, uint16(1))
	vfi.Write(utf16z("VarFileInfo"))
	align4(&vfi)
	var varBlock bytes.Buffer
	_ = binary.Write(&varBlock, binary.LittleEndian, uint16(0))
	_ = binary.Write(&varBlock, binary.LittleEndian, uint16(4))
	_ = binary.Write(&varBlock, binary.LittleEndian, uint16(0))
	varBlock.Write(utf16z("Translation"))
	align4(&varBlock)
	_ = binary.Write(&varBlock, binary.LittleEndian, uint16(0x0409))
	_ = binary.Write(&varBlock, binary.LittleEndian, uint16(0x04b0))
	vbBytes := varBlock.Bytes()
	binary.LittleEndian.PutUint16(vbBytes[0:2], uint16(len(vbBytes)))
	vfi.Write(vbBytes)
	vfiBytes := vfi.Bytes()
	binary.LittleEndian.PutUint16(vfiBytes[0:2], uint16(len(vfiBytes)))

	var root bytes.Buffer
	_ = binary.Write(&root, binary.LittleEndian, uint16(0))
	_ = binary.Write(&root, binary.LittleEndian, uint16(52)) // sizeof(VS_FIXEDFILEINFO)
	_ = binary.Write(&root, binary.LittleEndian, uint16(0))  // binary
	root.Write(utf16z("VS_VERSION_INFO"))
	align4(&root)
	// VS_FIXEDFILEINFO
	_ = binary.Write(&root, binary.LittleEndian, uint32(0xFEEF04BD)) // signature
	_ = binary.Write(&root, binary.LittleEndian, uint32(0x00010000)) // structVersion
	_ = binary.Write(&root, binary.LittleEndian, uint32(0x00020000)) // fileVersionMS 2.0
	_ = binary.Write(&root, binary.LittleEndian, uint32(0x00000000)) // fileVersionLS 0.0
	_ = binary.Write(&root, binary.LittleEndian, uint32(0x00020000)) // productVersionMS
	_ = binary.Write(&root, binary.LittleEndian, uint32(0x00000000)) // productVersionLS
	_ = binary.Write(&root, binary.LittleEndian, uint32(0x3F))       // fileFlagsMask
	_ = binary.Write(&root, binary.LittleEndian, uint32(0))          // fileFlags
	_ = binary.Write(&root, binary.LittleEndian, uint32(0x00040004)) // VOS_NT_WINDOWS32
	_ = binary.Write(&root, binary.LittleEndian, uint32(0x00000001)) // VFT_APP
	_ = binary.Write(&root, binary.LittleEndian, uint32(0))
	_ = binary.Write(&root, binary.LittleEndian, uint32(0))
	_ = binary.Write(&root, binary.LittleEndian, uint32(0))
	align4(&root)
	root.Write(sfiBytes)
	root.Write(vfiBytes)
	out := root.Bytes()
	binary.LittleEndian.PutUint16(out[0:2], uint16(len(out)))
	return out
}

func buildSYSO(items []rsrcItem) []byte {
	// Build minimal COFF object (IMAGE_FILE_MACHINE_AMD64 = 0x8664) with .rsrc section.
	// Group by typeID -> nameID -> langID
	typeMap := map[uint32]map[uint32][]rsrcItem{}
	var typeOrder []uint32
	for _, it := range items {
		if typeMap[it.typeID] == nil {
			typeMap[it.typeID] = map[uint32][]rsrcItem{}
			typeOrder = append(typeOrder, it.typeID)
		}
		typeMap[it.typeID][it.nameID] = append(typeMap[it.typeID][it.nameID], it)
	}

	// Calculate directory sizes
	dirSize := 16 + len(typeOrder)*8
	nameDirsOffset := dirSize
	for _, t := range typeOrder {
		dirSize += 16 + len(typeMap[t])*8
	}
	langDirsOffset := dirSize
	totalItems := 0
	for _, t := range typeOrder {
		for _, n := range typeMap[t] {
			dirSize += 16 + len(n)*8
			totalItems += len(n)
		}
	}
	dataEntriesOffset := dirSize
	dirSize += totalItems * 16

	var rsrc bytes.Buffer
	// Write placeholder directory + entries
	rsrc.Write(make([]byte, dirSize))
	dataOffsets := make([]uint32, totalItems)
	idx := 0
	for _, t := range typeOrder {
		for _, list := range typeMap[t] {
			for _, it := range list {
				align4(&rsrc)
				dataOffsets[idx] = uint32(rsrc.Len())
				rsrc.Write(it.data)
				idx++
			}
		}
	}
	align4(&rsrc)
	buf := rsrc.Bytes()

	// Fill root directory
	binary.LittleEndian.PutUint16(buf[14:16], uint16(len(typeOrder)))
	curNameDir := nameDirsOffset
	curLangDir := langDirsOffset
	curDataEntry := dataEntriesOffset
	idx = 0
	typeEntryPos := 16
	for _, t := range typeOrder {
		names := typeMap[t]
		var nameOrder []uint32
		for n := range names {
			nameOrder = append(nameOrder, n)
		}
		binary.LittleEndian.PutUint32(buf[typeEntryPos:typeEntryPos+4], t)
		binary.LittleEndian.PutUint32(buf[typeEntryPos+4:typeEntryPos+8], uint32(curNameDir)|0x80000000)
		typeEntryPos += 8

		binary.LittleEndian.PutUint16(buf[curNameDir+14:curNameDir+16], uint16(len(nameOrder)))
		nameEntryPos := curNameDir + 16
		curNameDir += 16 + len(nameOrder)*8

		for _, n := range nameOrder {
			langs := names[n]
			binary.LittleEndian.PutUint32(buf[nameEntryPos:nameEntryPos+4], n)
			binary.LittleEndian.PutUint32(buf[nameEntryPos+4:nameEntryPos+8], uint32(curLangDir)|0x80000000)
			nameEntryPos += 8

			binary.LittleEndian.PutUint16(buf[curLangDir+14:curLangDir+16], uint16(len(langs)))
			langEntryPos := curLangDir + 16
			curLangDir += 16 + len(langs)*8

			for _, it := range langs {
				binary.LittleEndian.PutUint32(buf[langEntryPos:langEntryPos+4], it.langID)
				binary.LittleEndian.PutUint32(buf[langEntryPos+4:langEntryPos+8], uint32(curDataEntry))
				langEntryPos += 8

				binary.LittleEndian.PutUint32(buf[curDataEntry:curDataEntry+4], dataOffsets[idx])
				binary.LittleEndian.PutUint32(buf[curDataEntry+4:curDataEntry+8], uint32(len(it.data)))
				curDataEntry += 16
				idx++
			}
		}
	}

	// Build COFF relocations for DataEntry.OffsetToData RVA (every dataEntry at curDataEntry + 0)
	var relocs bytes.Buffer
	for i := 0; i < totalItems; i++ {
		va := uint32(dataEntriesOffset + i*16)
		_ = binary.Write(&relocs, binary.LittleEndian, va)
		_ = binary.Write(&relocs, binary.LittleEndian, uint32(0)) // symbol index 0 (.rsrc)
		_ = binary.Write(&relocs, binary.LittleEndian, uint16(3)) // IMAGE_REL_AMD64_ADDR32NB
	}

	// COFF File Header (20 bytes) + Section Header (40 bytes)
	rawDataPtr := uint32(20 + 40)
	relocPtr := rawDataPtr + uint32(len(buf))
	symPtr := relocPtr + uint32(relocs.Len())

	var coff bytes.Buffer
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0x8664)) // AMD64
	_ = binary.Write(&coff, binary.LittleEndian, uint16(1))      // NumberOfSections
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))      // TimeDateStamp
	_ = binary.Write(&coff, binary.LittleEndian, symPtr)         // PointerToSymbolTable
	_ = binary.Write(&coff, binary.LittleEndian, uint32(1))      // NumberOfSymbols
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))      // SizeOfOptionalHeader
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))      // Characteristics

	// Section header ".rsrc"
	coff.Write([]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0})
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))          // VirtualSize
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))          // VirtualAddress
	_ = binary.Write(&coff, binary.LittleEndian, uint32(len(buf)))   // SizeOfRawData
	_ = binary.Write(&coff, binary.LittleEndian, rawDataPtr)         // PointerToRawData
	_ = binary.Write(&coff, binary.LittleEndian, relocPtr)           // PointerToRelocations
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))          // PointerToLinenumbers
	_ = binary.Write(&coff, binary.LittleEndian, uint16(totalItems)) // NumberOfRelocations
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))          // NumberOfLinenumbers
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0x40000040)) // INITIALIZED_DATA | MEM_READ

	coff.Write(buf)
	coff.Write(relocs.Bytes())

	// 1 Symbol: ".rsrc" section symbol (18 bytes) + string table size (4 bytes)
	coff.Write([]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0})
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))
	_ = binary.Write(&coff, binary.LittleEndian, int16(1))  // SectionNumber 1
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))
	coff.WriteByte(3) // IMAGE_SYM_CLASS_STATIC
	coff.WriteByte(0)
	_ = binary.Write(&coff, binary.LittleEndian, uint32(4)) // empty string table
	return coff.Bytes()
}

func main() {
	srcPath := flag.String("src", "", "Source JPG/PNG image")
	logoOut := flag.String("logo-out", "", "Output 256x256 PNG path")
	icoOut := flag.String("ico-out", "", "Output .ico path")
	sysoOut := flag.String("syso-out", "", "Output .syso path (optional)")
	desc := flag.String("desc", "AMURAN Monitor", "FileDescription for VERSIONINFO")
	noCrop := flag.Bool("no-crop", false, "Use full image bounds without inner squircle crop")
	flag.Parse()
	fullBounds = *noCrop

	f, err := os.Open(*srcPath)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		log.Fatal(err)
	}

	sizes := []int{256, 64, 48, 32, 16}
	var pngs [][]byte
	for _, sz := range sizes {
		resized := resizeBilinear(img, sz, sz)
		pngs = append(pngs, encodePNG(resized))
	}

	if *logoOut != "" {
		_ = os.MkdirAll(filepath.Dir(*logoOut), 0755)
		if err := os.WriteFile(*logoOut, pngs[0], 0644); err != nil {
			log.Fatal(err)
		}
	}
	if *icoOut != "" {
		_ = os.MkdirAll(filepath.Dir(*icoOut), 0755)
		if err := os.WriteFile(*icoOut, buildICO(pngs, sizes), 0644); err != nil {
			log.Fatal(err)
		}
	}
	if *sysoOut != "" {
		// Build RT_GROUP_ICON header + GRPICONDIRENTRY
		var grp bytes.Buffer
		_ = binary.Write(&grp, binary.LittleEndian, uint16(0))
		_ = binary.Write(&grp, binary.LittleEndian, uint16(1))
		_ = binary.Write(&grp, binary.LittleEndian, uint16(len(sizes)))
		var items []rsrcItem
		for i, sz := range sizes {
			wb := byte(sz)
			hb := byte(sz)
			if sz >= 256 {
				wb = 0
				hb = 0
			}
			grp.WriteByte(wb)
			grp.WriteByte(hb)
			grp.WriteByte(0)
			grp.WriteByte(0)
			_ = binary.Write(&grp, binary.LittleEndian, uint16(1))
			_ = binary.Write(&grp, binary.LittleEndian, uint16(32))
			_ = binary.Write(&grp, binary.LittleEndian, uint32(len(pngs[i])))
			_ = binary.Write(&grp, binary.LittleEndian, uint16(i+1))
			items = append(items, rsrcItem{typeID: 3, nameID: uint32(i + 1), langID: 0x0409, data: pngs[i]})
		}
		items = append(items, rsrcItem{typeID: 14, nameID: 1, langID: 0x0409, data: grp.Bytes()})
		items = append(items, rsrcItem{typeID: 16, nameID: 1, langID: 0x0409, data: buildVersionInfo(*desc)})
		manifest := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity version="2.2.0.0" processorArchitecture="amd64" name="BK.AMURANMonitor" type="win32"/>
  <description>AMURAN Monitor by BK</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security>
  </trustInfo>
</assembly>`
		items = append(items, rsrcItem{typeID: 24, nameID: 1, langID: 0x0409, data: []byte(manifest)})
		_ = os.MkdirAll(filepath.Dir(*sysoOut), 0755)
		if err := os.WriteFile(*sysoOut, buildSYSO(items), 0644); err != nil {
			log.Fatal(err)
		}
	}
}
