# Running Billing Reader on Windows

The Linux binary cannot be renamed to `.exe`. Build the app **on a Windows
PC**. The resulting `billing-reader.exe` is also **not self-contained**: the
machine that *runs* it still needs Tesseract and Poppler on `PATH`.

## What you need

| When | What |
| --- | --- |
| **Build** (create the `.exe`) | Go 1.24+, MSYS2 UCRT64 (`gcc`, `pkg-config`), Tesseract **libraries and headers** |
| **Run** (Scan / Estado de Cuenta) | `billing-reader.exe`, Tesseract + Spanish (`spa`) data, Poppler (`pdftoppm.exe` and `pdftotext.exe`) |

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
```

If the `spa` package name is not found, download `spa.traineddata` from
[tesseract-ocr/tessdata](https://github.com/tesseract-ocr/tessdata) and copy
it to `C:\msys64\ucrt64\share\tessdata`.

Check:

```
pkg-config --exists tesseract lept && echo OK
tesseract --list-langs
```

`spa` should appear in the language list.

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

### 5. PATH, then compile

Add both of these to the Windows user **PATH**, then **restart VSCode** (or
open a new terminal):

- `C:\msys64\ucrt64\bin` — `gcc`, `pkg-config`, Tesseract
- the Poppler folder that contains `pdftoppm.exe`

In VSCode’s terminal, or in **MSYS2 UCRT64** (where `C:\Users\...` is
`/c/Users/...`):

```
cd path\to\billing-reader
go build -o billing-reader.exe ./cmd/billing-reader
.\billing-reader.exe
```

The first build downloads Go modules and needs internet. If `go build`
cannot find `gcc` or `pkg-config`, that terminal does not see
`C:\msys64\ucrt64\bin`.

## Deploying to another Windows PC

Copying **only** `billing-reader.exe` is not enough. The other PC must also
have:

- Tesseract, including `spa` trained data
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
| OCR / language error | Tesseract or `spa` traineddata missing |
| `gcc` / `pkg-config` during `go build` | MSYS2 UCRT64 `bin` not on PATH |
