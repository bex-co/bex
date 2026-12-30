/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package staticserver

import (
	"path"
	"strings"
)

// utf8Charset is the charset a text type is declared with.
const utf8Charset = "; charset=utf-8"

// renderType is the type Render's static sites serve a file of this name
// under, with no charset: its extension's, whatever case it is written in, in
// renderTypeTable, else binary/octet-stream. Read on 2,001 files of 92
// extensions on 290 Render static sites on 2026-12-30, every one as this table
// says but the four a header rule types (w8-routine/588, ADR029 § Render's
// types by extension).
func renderType(name string) string {
	if t := renderTypes[strings.ToLower(path.Ext(name))]; t != "" {
		return t
	}
	return "binary/octet-stream"
}

// contentType is the type the file at servedPath is served under when no
// header rule gives another: renderType's, declared UTF-8 when its origin
// found the bytes so (declareUTF8Text).
func contentType(servedPath, originType string) string {
	t := renderType(servedPath)
	if isText(t) && strings.HasSuffix(originType, utf8Charset) {
		return t + utf8Charset
	}
	return t
}

// isText reports whether a type of renderType's is one that names a charset.
func isText(t string) bool { return strings.HasPrefix(t, "text/") }

// renderTypes is renderTypeTable by extension, its dot included.
var renderTypes = func() map[string]string {
	types := map[string]string{}
	for line := range strings.Lines(renderTypeTable) {
		typ, exts, _ := strings.Cut(strings.TrimSpace(line), " ")
		for ext := range strings.FieldsSeq(exts) {
			types["."+ext] = typ
		}
	}
	return types
}()

// renderTypeTable is one "<type> <extension>..." a line: what a Go program
// (mime.TypeByExtension) finds on Ubuntu 20.04, which is what Render serves.
// The first lines are Go's own types for the extensions Ubuntu's file does not
// name: .avif, .vtt and .webp were read on Render, the others follow. The rest
// is that file, /etc/mime.types of mime-support 3.64ubuntu1 (public domain),
// each extension on the last line that names it, the one Go keeps.
const renderTypeTable = `
image/apng apng
image/avif avif
image/jpeg jfif pjp pjpeg
image/webp webp
text/html ehtml
text/vtt vtt
text/xml xbl

application/andrew-inset ez
application/annodex anx
application/atom+xml atom
application/atomcat+xml atomcat
application/atomserv+xml atomsrv
application/bbolin lin
application/cu-seeme cu
application/davmount+xml davmount
application/dicom dcm
application/dsptype tsp
application/ecmascript es
application/epub+zip epub
application/font-tdpfr pfr
application/gzip gz
application/hta hta
application/java-archive jar
application/java-serialized-object ser
application/java-vm class
application/javascript js mjs
application/json json
application/ld+json jsonld
application/m3g m3g
application/mac-binhex40 hqx
application/mathematica nb nbp
application/mbox mbox
application/msaccess mdb
application/msword doc dot
application/mxf mxf
application/octet-stream bin deploy msp msu
application/oda oda
application/oebps-package+xml opf
application/ogg ogx
application/onenote one onepkg onetmp onetoc2
application/pdf pdf
application/pgp-encrypted pgp
application/pgp-keys key
application/pgp-signature sig
application/pics-rules prf
application/postscript ai eps eps2 eps3 epsf epsi ps
application/rar rar
application/rdf+xml rdf
application/rtf rtf
application/sla stl
application/smil+xml smi smil
application/vnd.android.package-archive apk
application/vnd.cinderella cdy
application/vnd.debian.binary-package ddeb
application/vnd.font-fontforge-sfd sfd
application/vnd.google-earth.kml+xml kml
application/vnd.google-earth.kmz kmz
application/vnd.mozilla.xul+xml xul
application/vnd.ms-excel xlb xls xlt
application/vnd.ms-excel.addin.macroEnabled.12 xlam
application/vnd.ms-excel.sheet.binary.macroEnabled.12 xlsb
application/vnd.ms-excel.sheet.macroEnabled.12 xlsm
application/vnd.ms-excel.template.macroEnabled.12 xltm
application/vnd.ms-fontobject eot
application/vnd.ms-officetheme thmx
application/vnd.ms-pki.seccat cat
application/vnd.ms-powerpoint pps ppt
application/vnd.ms-powerpoint.addin.macroEnabled.12 ppam
application/vnd.ms-powerpoint.presentation.macroEnabled.12 pptm
application/vnd.ms-powerpoint.slide.macroEnabled.12 sldm
application/vnd.ms-powerpoint.slideshow.macroEnabled.12 ppsm
application/vnd.ms-powerpoint.template.macroEnabled.12 potm
application/vnd.ms-word.document.macroEnabled.12 docm
application/vnd.ms-word.template.macroEnabled.12 dotm
application/vnd.oasis.opendocument.chart odc
application/vnd.oasis.opendocument.database odb
application/vnd.oasis.opendocument.formula odf
application/vnd.oasis.opendocument.graphics odg
application/vnd.oasis.opendocument.graphics-template otg
application/vnd.oasis.opendocument.image odi
application/vnd.oasis.opendocument.presentation odp
application/vnd.oasis.opendocument.presentation-template otp
application/vnd.oasis.opendocument.spreadsheet ods
application/vnd.oasis.opendocument.spreadsheet-template ots
application/vnd.oasis.opendocument.text odt
application/vnd.oasis.opendocument.text-master odm
application/vnd.oasis.opendocument.text-template ott
application/vnd.oasis.opendocument.text-web oth
application/vnd.openxmlformats-officedocument.presentationml.presentation pptx
application/vnd.openxmlformats-officedocument.presentationml.slide sldx
application/vnd.openxmlformats-officedocument.presentationml.slideshow ppsx
application/vnd.openxmlformats-officedocument.presentationml.template potx
application/vnd.openxmlformats-officedocument.spreadsheetml.sheet xlsx
application/vnd.openxmlformats-officedocument.spreadsheetml.template xltx
application/vnd.openxmlformats-officedocument.wordprocessingml.document docx
application/vnd.openxmlformats-officedocument.wordprocessingml.template dotx
application/vnd.rim.cod cod
application/vnd.smaf mmf
application/vnd.stardivision.calc sdc
application/vnd.stardivision.chart sds
application/vnd.stardivision.draw sda
application/vnd.stardivision.impress sdd
application/vnd.stardivision.writer sdw
application/vnd.stardivision.writer-global sgl
application/vnd.sun.xml.calc sxc
application/vnd.sun.xml.calc.template stc
application/vnd.sun.xml.draw sxd
application/vnd.sun.xml.draw.template std
application/vnd.sun.xml.impress sxi
application/vnd.sun.xml.impress.template sti
application/vnd.sun.xml.math sxm
application/vnd.sun.xml.writer sxw
application/vnd.sun.xml.writer.global sxg
application/vnd.sun.xml.writer.template stw
application/vnd.symbian.install sis
application/vnd.tcpdump.pcap cap pcap
application/vnd.visio vsd vss vst vsw
application/vnd.wap.wbxml wbxml
application/vnd.wap.wmlc wmlc
application/vnd.wap.wmlscriptc wmlsc
application/vnd.wordperfect wpd
application/vnd.wordperfect5.1 wp5
application/wasm wasm
application/x-123 wk
application/x-7z-compressed 7z
application/x-abiword abw
application/x-apple-diskimage dmg
application/x-bcpio bcpio
application/x-bittorrent torrent
application/x-cab cab
application/x-cbr cbr
application/x-cbz cbz
application/x-cdf cda cdf
application/x-cdlink vcd
application/x-chess-pgn pgn
application/x-comsol mph
application/x-cpio cpio
application/x-debian-package deb udeb
application/x-director dcr dir dxr
application/x-dms dms
application/x-doom wad
application/x-dvi dvi
application/x-font gsf pfa pfb
application/x-font-pcf pcf
application/x-freemind mm
application/x-futuresplash spl
application/x-ganttproject gan
application/x-gnumeric gnumeric
application/x-go-sgf sgf
application/x-graphing-calculator gcf
application/x-gtar gtar
application/x-gtar-compressed taz tgz
application/x-hdf hdf
application/x-hwp hwp
application/x-ica ica
application/x-info info
application/x-internet-signup ins isp
application/x-iphone iii
application/x-iso9660-image iso
application/x-jam jam
application/x-java-jnlp-file jnlp
application/x-jmol jmz
application/x-kchart chrt
application/x-killustrator kil
application/x-koan skd skm skp skt
application/x-kpresenter kpr kpt
application/x-kspread ksp
application/x-kword kwd kwt
application/x-latex latex
application/x-lha lha
application/x-lyx lyx
application/x-lzh lzh
application/x-lzx lzx
application/x-maker book fb fbdoc fm frame frm maker
application/x-mif mif
application/x-mpegURL m3u8
application/x-ms-application application
application/x-ms-manifest manifest
application/x-ms-wmd wmd
application/x-ms-wmz wmz
application/x-msdos-program bat com dll exe
application/x-msi msi
application/x-netcdf nc
application/x-ns-proxy-autoconfig pac
application/x-nwc nwc
application/x-object o
application/x-oz-application oza
application/x-pkcs7-certreqresp p7r
application/x-pkcs7-crl crl
application/x-python-code pyc pyo
application/x-qgis qgs shp shx
application/x-quicktimeplayer qtl
application/x-rdp rdp
application/x-redhat-package-manager rpm
application/x-rss+xml rss
application/x-ruby rb
application/x-scilab sce sci
application/x-scilab-xcos xcos
application/x-shar shar
application/x-shockwave-flash swf swfl
application/x-silverlight scr
application/x-sql sql
application/x-stuffit sit sitx
application/x-sv4cpio sv4cpio
application/x-sv4crc sv4crc
application/x-tar tar
application/x-tex-gf gf
application/x-tex-pk pk
application/x-texinfo texi texinfo
application/x-trash % bak old sik ~
application/x-troff roff t tr
application/x-troff-man man
application/x-troff-me me
application/x-troff-ms ms
application/x-ustar ustar
application/x-wais-source src
application/x-wingz wz
application/x-x509-ca-cert crt
application/x-xcf xcf
application/x-xfig fig
application/x-xpinstall xpi
application/x-xz xz
application/xhtml+xml xht xhtml
application/xml xml xsd
application/xslt+xml xsl xslt
application/xspf+xml xspf
application/zip zip
audio/amr amr
audio/amr-wb awb
audio/annodex axa
audio/basic au snd
audio/csound csd orc sco
audio/flac flac
audio/midi kar mid midi
audio/mpeg m4a mp2 mp3 mpega mpga
audio/ogg oga ogg opus spx
audio/prs.sid sid
audio/x-aiff aif aifc aiff
audio/x-gsm gsm
audio/x-mpegurl m3u
audio/x-ms-wax wax
audio/x-ms-wma wma
audio/x-pn-realaudio ram rm
audio/x-realaudio ra
audio/x-scpls pls
audio/x-sd2 sd2
audio/x-wav wav
chemical/x-alchemy alc
chemical/x-cache cac cache
chemical/x-cache-csf csf
chemical/x-cactvs-binary cascii cbin ctab
chemical/x-cdx cdx
chemical/x-cerius cer
chemical/x-chem3d c3d
chemical/x-chemdraw chm
chemical/x-cif cif
chemical/x-cmdf cmdf
chemical/x-cml cml
chemical/x-compass cpa
chemical/x-crossfire bsd
chemical/x-csml csm csml
chemical/x-ctx ctx
chemical/x-cxf cef cxf
chemical/x-embl-dl-nucleotide emb embl
chemical/x-galactic-spc spc
chemical/x-gamess-input gam gamin inp
chemical/x-gaussian-checkpoint fch fchk
chemical/x-gaussian-cube cub
chemical/x-gaussian-input gau gjc gjf
chemical/x-gaussian-log gal
chemical/x-gcg8-sequence gcg
chemical/x-genbank gen
chemical/x-hin hin
chemical/x-isostar ist istr
chemical/x-jcamp-dx dx jdx
chemical/x-kinemage kin
chemical/x-macmolecule mcm
chemical/x-macromodel-input mmd mmod
chemical/x-mdl-molfile mol
chemical/x-mdl-rdfile rd
chemical/x-mdl-rxnfile rxn
chemical/x-mdl-sdfile sd sdf
chemical/x-mdl-tgf tgf
chemical/x-mmcif mcif
chemical/x-mol2 mol2
chemical/x-molconn-Z b
chemical/x-mopac-graph gpt
chemical/x-mopac-input mop mopcrt mpc zmt
chemical/x-mopac-out moo
chemical/x-mopac-vib mvb
chemical/x-ncbi-asn1-ascii prt
chemical/x-ncbi-asn1-binary aso val
chemical/x-ncbi-asn1-spec asn
chemical/x-pdb ent pdb
chemical/x-rosdal ros
chemical/x-swissprot sw
chemical/x-vamas-iso14976 vms
chemical/x-vmd vmd
chemical/x-xtel xtel
chemical/x-xyz xyz
font/collection ttc
font/ttf otf ttf
font/woff woff
font/woff2 woff2
image/gif gif
image/ief ief
image/jp2 jp2 jpg2
image/jpeg jpe jpeg jpg
image/jpm jpm
image/jpx jpf jpx
image/pcx pcx
image/png png
image/svg+xml svg svgz
image/tiff tif tiff
image/vnd.djvu djv djvu
image/vnd.microsoft.icon ico
image/vnd.wap.wbmp wbmp
image/x-canon-cr2 cr2
image/x-canon-crw crw
image/x-cmu-raster ras
image/x-coreldraw cdr
image/x-coreldrawpattern pat
image/x-coreldrawtemplate cdt
image/x-corelphotopaint cpt
image/x-epson-erf erf
image/x-jg art
image/x-jng jng
image/x-ms-bmp bmp
image/x-nikon-nef nef
image/x-olympus-orf orf
image/x-photoshop psd
image/x-portable-anymap pnm
image/x-portable-bitmap pbm
image/x-portable-graymap pgm
image/x-portable-pixmap ppm
image/x-rgb rgb
image/x-xbitmap xbm
image/x-xpixmap xpm
image/x-xwindowdump xwd
message/rfc822 eml
model/iges iges igs
model/mesh mesh msh silo
model/x3d+binary x3db
model/x3d+vrml x3dv
model/x3d+xml x3d
text/cache-manifest appcache
text/calendar ics icz
text/css css
text/csv csv
text/h323 323
text/html htm html shtml
text/iuls uls
text/markdown markdown md
text/mathml mml
text/plain asc brf pot srt text txt
text/richtext rtx
text/scriptlet sct wsc
text/tab-separated-values tsv
text/texmacs tm
text/turtle ttl
text/vcard vcard vcf
text/vnd.sun.j2me.app-descriptor jad
text/vnd.wap.wml wml
text/vnd.wap.wmlscript wmls
text/x-bibtex bib
text/x-boo boo
text/x-c++hdr h++ hh hpp hxx
text/x-c++src c++ cc cpp cxx
text/x-chdr h
text/x-component htc
text/x-csh csh
text/x-csrc c
text/x-diff diff patch
text/x-dsrc d
text/x-haskell hs
text/x-java java
text/x-lilypond ly
text/x-literate-haskell lhs
text/x-moc moc
text/x-pascal p pas
text/x-pcs-gcd gcd
text/x-perl pl pm
text/x-python py
text/x-scala scala
text/x-setext etx
text/x-sfv sfv
text/x-sh sh
text/x-tcl tcl tk
text/x-tex cls ltx sty tex
text/x-vcalendar vcs
video/3gpp 3gp
video/annodex axv
video/dl dl
video/dv dif dv
video/fli fli
video/gl gl
video/MP2T ts
video/mp4 mp4
video/mpeg mpe mpeg mpg
video/ogg ogv
video/quicktime mov qt
video/vnd.mpegurl mxu
video/webm webm
video/x-flv flv
video/x-la-asf lsf lsx
video/x-matroska mkv mpv
video/x-mng mng
video/x-ms-asf asf asx
video/x-ms-wm wm
video/x-ms-wmv wmv
video/x-ms-wmx wmx
video/x-ms-wvx wvx
video/x-msvideo avi
video/x-sgi-movie movie
x-conference/x-cooltalk ice
x-epoc/x-sisx-app sisx
x-world/x-vrml vrm vrml wrl
`
