// Package assets embeds the images used by the desktop GUI.
package assets

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

var (
	//go:embed login_morning.png
	loginMorning []byte
	//go:embed login_night.png
	loginNight []byte
	//go:embed login_water.png
	loginWater []byte
	//go:embed Loading.png
	loading []byte
	//go:embed Empty.png
	empty []byte
	//go:embed Error.png
	errorImage []byte
	//go:embed Head.png
	head []byte
)

var (
	// LoginMorning is shown on the splash screen in the morning and day.
	LoginMorning = fyne.NewStaticResource("login_morning.png", loginMorning)
	// LoginNight is shown on the splash screen in the evening and night.
	LoginNight = fyne.NewStaticResource("login_night.png", loginNight)
	// LoginWater is shown on the splash screen while connecting.
	LoginWater = fyne.NewStaticResource("login_water.png", loginWater)
	// Loading is shown in place of the file list while a folder loads.
	Loading = fyne.NewStaticResource("Loading.png", loading)
	// Empty is shown when a folder or a search has no items.
	Empty = fyne.NewStaticResource("Empty.png", empty)
	// Error is shown when a folder could not be loaded.
	Error = fyne.NewStaticResource("Error.png", errorImage)
	// Head is the user picture in the header of the main window.
	Head = fyne.NewStaticResource("Head.png", head)
)

// File type icons shown in the file list when an item has no preview.
var (
	//go:embed FileType/ApkType.png
	fileTypeApk []byte
	//go:embed FileType/CADType.png
	fileTypeCAD []byte
	//go:embed FileType/DocType.png
	fileTypeDoc []byte
	//go:embed FileType/ExeType.png
	fileTypeExe []byte
	//go:embed FileType/FolderType.png
	fileTypeFolder []byte
	//go:embed FileType/ImgType.png
	fileTypeImg []byte
	//go:embed FileType/IpaType.png
	fileTypeIpa []byte
	//go:embed FileType/MixFileType.png
	fileTypeMixFile []byte
	//go:embed FileType/MusicType.png
	fileTypeMusic []byte
	//go:embed FileType/OtherType.png
	fileTypeOther []byte
	//go:embed FileType/PdfType.png
	fileTypePdf []byte
	//go:embed FileType/PptType.png
	fileTypePpt []byte
	//go:embed FileType/RarType.png
	fileTypeRar []byte
	//go:embed FileType/TorrentType.png
	fileTypeTorrent []byte
	//go:embed FileType/TxtType.png
	fileTypeTxt []byte
	//go:embed FileType/VideoType.png
	fileTypeVideo []byte
	//go:embed FileType/VsdType.png
	fileTypeVsd []byte
	//go:embed FileType/XlsType.png
	fileTypeXls []byte
)

var (
	FileTypeApk     = fyne.NewStaticResource("ApkType.png", fileTypeApk)
	FileTypeCAD     = fyne.NewStaticResource("CADType.png", fileTypeCAD)
	FileTypeDoc     = fyne.NewStaticResource("DocType.png", fileTypeDoc)
	FileTypeExe     = fyne.NewStaticResource("ExeType.png", fileTypeExe)
	FileTypeFolder  = fyne.NewStaticResource("FolderType.png", fileTypeFolder)
	FileTypeImg     = fyne.NewStaticResource("ImgType.png", fileTypeImg)
	FileTypeIpa     = fyne.NewStaticResource("IpaType.png", fileTypeIpa)
	FileTypeMixFile = fyne.NewStaticResource("MixFileType.png", fileTypeMixFile)
	FileTypeMusic   = fyne.NewStaticResource("MusicType.png", fileTypeMusic)
	FileTypeOther   = fyne.NewStaticResource("OtherType.png", fileTypeOther)
	FileTypePdf     = fyne.NewStaticResource("PdfType.png", fileTypePdf)
	FileTypePpt     = fyne.NewStaticResource("PptType.png", fileTypePpt)
	FileTypeRar     = fyne.NewStaticResource("RarType.png", fileTypeRar)
	FileTypeTorrent = fyne.NewStaticResource("TorrentType.png", fileTypeTorrent)
	FileTypeTxt     = fyne.NewStaticResource("TxtType.png", fileTypeTxt)
	FileTypeVideo   = fyne.NewStaticResource("VideoType.png", fileTypeVideo)
	FileTypeVsd     = fyne.NewStaticResource("VsdType.png", fileTypeVsd)
	FileTypeXls     = fyne.NewStaticResource("XlsType.png", fileTypeXls)
)
