# Running TransferMatcher on Windows

The Linux binary cannot be renamed to `.exe`. Build the app **on a Windows
PC**. The resulting `billing-reader.exe` is also **not self-contained**: the
machine that *runs* it still needs Tesseract and Poppler on `PATH`.

On Windows the UI uses Fyne’s **dark** theme. Estado de Cuenta parsing
always runs `pdftotext -layout`; the text is written to a temporary file
instead of stdout, which some Windows Poppler builds do not handle.

**Note**: TransferMatcher automatically normalizes Windows line endings (`\r\n`)
to Unix line endings (`\n`) for proper regex matching. This ensures Transaction
IDs are correctly extracted on Windows. See [WINDOWS_LINE_ENDINGS_FIX.md](WINDOWS_LINE_ENDINGS_FIX.md)
for technical details.

## What you need

| When | What |
| --- | --- |
| **Build** (create the `.exe`) | Go 1.24+, MSYS2 UCRT64 (`gcc`, `pkg-config`), Tesseract **libraries and headers** |
| **Run** (Scan / Estado de Cuenta) | `billing-reader.exe`, Tesseract + Spanish (`spa`) **and** English (`eng`) data, `TESSDATA_PREFIX`, Poppler (`pdftoppm.exe` and `pdftotext.exe`) |

`gcc` is not required on a PC that only *runs* an `.exe` built elsewhere, but
Tesseract and Poppler are.

## Recommended approach: develop and build on Windows

Install the editor and toolchain on the Windows machine, copy or clone this
repository there, then build and run locally.

### 1. VSCode and Go (optional editor, required compiler)

1. Install [VSCode](https://code.visualstudio.com/) and the **Go** extension (`golang.go`).
2. Install Go 1.24+ from [https://go.dev/dl/](https://go.dev/dl/) (Windows `.msi`).
3. Open **Command Prompt** or **PowerShell** and check:

```
go version
```

### 2. MSYS2 (this is where `pacman` comes from)

`pacman` is **not** a built-in Windows command. It appears after you install
[MSYS2](https://www.msys2.org/).

1. Run the MSYS2 installer (default folder: `C:\msys64`).
2. Open **MSYS2 UCRT64** from the Start menu (not the orange “MSYS2 MSYS”
   shortcut). The prompt should look like `UCRT64`.
3. Update, then install the C compiler:

```
pacman -Syu
```

If it asks you to close the window, close it, open **MSYS2 UCRT64** again,
then:

```
pacman -Su
pacman -S mingw-w64-ucrt-x86_64-gcc mingw-w64-ucrt-x86_64-pkgconf
```

Check:

```
gcc --version
pkg-config --version
```

### 3. Tesseract (needed to build *and* to Scan)

Still in **MSYS2 UCRT64**:

```
pacman -S mingw-w64-ucrt-x86_64-tesseract-ocr
pacman -S mingw-w64-ucrt-x86_64-tesseract-data-spa
pacman -S mingw-w64-ucrt-x86_64-tesseract-data-eng
```

The app OCRs with `spa+eng`. **Both** language packs are required on
Windows. Spanish covers the SMS text; English is needed for the trained
data Tesseract expects as a fallback.

If a `tesseract-data-*` package name is not found, download
`spa.traineddata` and `eng.traineddata` from
[tesseract-ocr/tessdata](https://github.com/tesseract-ocr/tessdata) and copy
them to `C:\msys64\ucrt64\share\tessdata`.

Check:

```
pkg-config --exists tesseract lept && echo OK
tesseract --list-langs
```

Both `spa` and `eng` should appear in the language list.

### 4. Poppler (needed at run time)

This is a separate Windows zip, not an MSYS2 package.

1. Download a release from
   [oschwartz10612/poppler-windows](https://github.com/oschwartz10612/poppler-windows/releases).
2. Unzip it (for example to `C:\poppler`).
3. Find the folder that contains `pdftoppm.exe` and `pdftotext.exe` (usually
   a `bin` or `Library\bin` directory).

Check later from a terminal that has that folder on `PATH`:

```
pdftoppm -v
pdftotext -v
```

### 5. PATH, `TESSDATA_PREFIX`, then compile

Add both of these to the Windows user **PATH**:

- `C:\msys64\ucrt64\bin` — `gcc`, `pkg-config`, Tesseract
- the Poppler folder that contains `pdftoppm.exe`

Also create a user environment variable:

| Variable | Value |
| --- | --- |
| `TESSDATA_PREFIX` | `C:\msys64\ucrt64\share\tessdata` |

That is the folder where `spa.traineddata` and `eng.traineddata` are
installed. Without it, Scan can fail on Windows even when the language
packages are present (`Failed to init API` / language not found).

In Windows: **Settings → System → About → Advanced system settings →
Environment Variables…** (or search “environment variables”). Add
`TESSDATA_PREFIX` under **User variables**. Then **restart VSCode** (or
open a new terminal) so `PATH` and `TESSDATA_PREFIX` are picked up.

In Command Prompt, check:

```
echo %TESSDATA_PREFIX%
```

The value should be `C:\msys64\ucrt64\share\tessdata`. In PowerShell use
`$env:TESSDATA_PREFIX`.

In VSCode’s terminal, or in **MSYS2 UCRT64** (where `C:\Users\...` is
`/c/Users/...`):

```
cd path\to\billing-reader
go build -o TransferMatcher.exe ./cmd/billing-reader
.\TransferMatcher.exe
```

**Recommended: Build with version information:**

Use the `build.bat` script to automatically inject git version information
(tag, branch, commit hash, build date) into the About dialog:

```
cd path\to\billing-reader
build.bat
.\TransferMatcher.exe
```

This information is displayed in **Help → About TransferMatcher**, under the app logo. The same logo is the window icon (top-left of the title bar) on Linux and Windows.

`build.bat` also creates a **TransferMatcher** shortcut on the Windows desktop, pointing at the `TransferMatcher.exe` just built. Double-click that shortcut to open the app. The shortcut uses the icon embedded in the `.exe` (`cmd/billing-reader/rsrc_windows_amd64.syso`, generated from `tm-logo.png`). The Windows executable is a windowed app, so double-clicking it does not open a console; scan logs are still written next to the executable. If you move the executable, run the script again from the project folder:

```
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\create-desktop-shortcut.ps1 -ExePath .\TransferMatcher.exe
```

The first build downloads Go modules and needs internet. If `go build`
cannot find `gcc` or `pkg-config`, that terminal does not see
`C:\msys64\ucrt64\bin`.

## Deploying to another Windows PC

Copying **only** `billing-reader.exe` is not enough. The other PC must also
have:

- Tesseract, including **`spa` and `eng`** trained data
- `TESSDATA_PREFIX` set to `C:\msys64\ucrt64\share\tessdata` (or wherever
  those `.traineddata` files live on that PC)
- Poppler `pdftoppm.exe` and `pdftotext.exe`
- those tools on `PATH`

Otherwise the window may open, but **Scan** will fail when it cannot find
OCR or the PDF tools.

## Why not `GOOS=windows go build` on Linux?

Fyne and `gosseract` use **cgo**. Cross-compiling them from Linux to Windows
needs a MinGW cross-compiler **and** Windows builds of Tesseract/Leptonica.
Building natively on Windows (above) is much simpler.

## If Scan fails on Windows

| Error / symptom | Likely cause |
| --- | --- |
| `pdftoppm not found in PATH` | Poppler `bin` is not on PATH |
| `pdftotext not found in PATH` | Same; Estado de Cuenta needs `pdftotext.exe` |
| Estado de Cuenta rows not recognized | The app already runs `pdftotext -layout`. On Windows it writes a temp `.txt` instead of stdout. Confirm `pdftotext -layout file.pdf` works in a Command Prompt. |
| No matches found (Transaction IDs not extracted) | This was a known issue with Windows line endings (`\r\n`). **Fixed**: The app now automatically normalizes line endings. Rebuild with the latest code. |
| OCR / language error | Tesseract missing, or `spa` / `eng` traineddata missing, or `TESSDATA_PREFIX` not set to `C:\msys64\ucrt64\share\tessdata` |
| `gcc` / `pkg-config` during `go build` | MSYS2 UCRT64 `bin` not on PATH |
