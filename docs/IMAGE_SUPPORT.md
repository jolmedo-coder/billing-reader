# Image File Support

TransferMatcher now supports processing image files directly alongside PDF files.

## Supported Image Formats

- **JPG** (`.jpg`)
- **JPEG** (`.jpeg`) 
- **PNG** (`.png`)

## How It Works

### File Selection

The **File** menu now provides separate options for adding transfer files:

1. **Add Transfers PDF...** - Select a single PDF file
2. **Add Transfer Image...** - Select a single image file (JPG, JPEG, or PNG)
3. **Add PDFs Folder...** - Select a folder containing PDF files
4. **Add Images Folder...** - Select a folder containing image files

All selected files (PDFs and images) are processed together in a unified workflow.

### Processing

When scanning, TransferMatcher automatically detects the file type:

- **PDF files**: Rendered to images using `pdftoppm`, then processed with OCR
- **Image files**: Processed directly with OCR (skips the rendering step)

This allows for:
- Faster processing of image files
- Mixed batches of PDFs and images
- Uniform worker handling regardless of file type

### Worker Pool

The parallel worker pool processes both file types efficiently:
- Each worker can handle either a PDF or an image
- File type detection is automatic
- Same progress reporting for both types
- Error handling is consistent across file types

## Use Cases

Image file support is useful when:
- You have screenshots from mobile banking apps (often saved as PNG or JPG)
- You've already extracted pages from PDFs as images
- You want to process a mix of PDF bank statements and screenshot images
- You want faster processing for image-only workflows (skips PDF rendering)

## Technical Details

### File Type Detection

The app uses file extensions to determine type:
- `.pdf` → PDF processing (pdftoppm + OCR)
- `.jpg`, `.jpeg`, `.png` → Direct OCR

### OCR Processing

- **For images**: OCR is applied directly to the file
- **For PDFs**: Each page is rendered to PNG, then OCR is applied to each rendered page

Both paths use the same Tesseract OCR engine and pattern matching logic.

### Caching

The per-file cache works the same way for both PDFs and images:
- Results are cached by full file path
- Adding new files only processes the new files
- Removing files immediately updates results without re-processing

## UI Updates

All UI references have been updated to use "transfer files" instead of "PDFs" to reflect the multi-format support:
- Status messages show "X transfer file(s) selected"
- Dialog titles refer to "Transfer Files"
- Progress indicators show "Processing files" instead of "Processing PDFs"

## Example Workflow

1. Select "File" → "Add Transfer Image..." and choose banking app screenshots
2. Select "File" → "Add PDFs Folder..." and choose a folder with PDF statements
3. Select "Estado de Cuenta" → "Add/Replace..." and choose your bank statement
4. Select "Scan" → "Start" to process all files together
5. Export matched or unmatched transfers as CSV or XLSX

The worker pool will process PDFs and images in parallel, automatically handling each file type appropriately.
