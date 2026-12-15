// PDFium is loaded only by this separate process, never by Photo Lite Fast.
#define NOMINMAX
#include <windows.h>
#include <fpdfview.h>
#include <algorithm>
#include <cmath>
#include <cstdio>
#include <iostream>
#include <limits>
#include <climits>
#include <type_traits>
#include <memory>
#include <string>
#include <utility>
#include <vector>

// Read on demand, not the whole PDF into RAM. Wide paths work for Unicode
// filenames and mapped/network drives, without the WinRT StorageFile layer.
static int read_block(void* param, unsigned long offset, unsigned char* buffer,
                      unsigned long size) {
    auto file = static_cast<FILE*>(param);
    return _fseeki64(file, offset, SEEK_SET) == 0 &&
           fread(buffer, 1, size, file) == size;
}
struct PdfLibrary {
    PdfLibrary() { FPDF_InitLibrary(); }
    ~PdfLibrary() { FPDF_DestroyLibrary(); }
};
struct DocumentCloser { void operator()(FPDF_DOCUMENT p) const { FPDF_CloseDocument(p); } };
struct PageCloser { void operator()(FPDF_PAGE p) const { FPDF_ClosePage(p); } };
struct BitmapCloser { void operator()(FPDF_BITMAP p) const { FPDFBitmap_Destroy(p); } };
static int failure(const char* message, int code) {
    std::cerr << message << std::endl;
    return code;
}

int wmain(int argc, wchar_t** argv) {
    if (argc != 7) return failure("Invalid helper arguments", 2);
    try {
        PdfLibrary lib;
        std::unique_ptr<FILE, decltype(&fclose)> file(_wfopen(argv[1], L"rb"), fclose);
        if (!file) return failure("Cannot read PDF file", 3);
        if (_fseeki64(file.get(), 0, SEEK_END) != 0) return failure("Cannot seek PDF file", 3);
        auto length = _ftelli64(file.get());
        if (length <= 0 || static_cast<unsigned long long>(length) > ULONG_MAX)
            return failure("Empty PDF or file exceeds 4 GiB", 3);
        FPDF_FILEACCESS access{};
        access.m_FileLen = static_cast<unsigned long>(length);
        access.m_GetBlock = read_block;
        access.m_Param = file.get();
        std::unique_ptr<std::remove_pointer_t<FPDF_DOCUMENT>, DocumentCloser> pdf(FPDF_LoadCustomDocument(&access, nullptr));
        if (!pdf) {
            std::cerr << "PDFium load error " << FPDF_GetLastError() << std::endl;
            return 4;
        }
        const unsigned long index = std::stoul(argv[2]);
        const int count = FPDF_GetPageCount(pdf.get());
        if (count <= 0 || index >= static_cast<unsigned long>(count))
            return failure("Page index out of range", 5);
        std::unique_ptr<std::remove_pointer_t<FPDF_PAGE>, PageCloser> page(FPDF_LoadPage(pdf.get(), static_cast<int>(index)));
        if (!page) return failure("PDFium cannot load page", 5);
        const double pw = FPDF_GetPageWidthF(page.get()), ph = FPDF_GetPageHeightF(page.get());
        if (!std::isfinite(pw) || !std::isfinite(ph) || pw <= 0 || ph <= 0)
            return failure("Invalid PDF page size", 6);
        const auto limit = std::clamp(std::stoul(argv[3]), 1ul, 6000ul);
        const auto widthLimit = std::clamp(std::stoul(argv[4]), 1ul, limit);
        const auto heightLimit = std::clamp(std::stoul(argv[5]), 1ul, limit);
        auto dims = [&](unsigned long w, unsigned long h) {
            const double scale = std::min(double(w) / pw, double(h) / ph);
            return std::pair<int,int>{
                int(std::clamp(std::lround(pw*scale), 1l, long(w))),
                int(std::clamp(std::lround(ph*scale), 1l, long(h)))};
        };
        const auto [ow,oh] = dims(limit,limit);
        const auto [w,h] = dims(widthLimit,heightLimit);
        std::vector<unsigned char> bgra(size_t(w)*size_t(h)*4);
        std::unique_ptr<std::remove_pointer_t<FPDF_BITMAP>, BitmapCloser> bitmap(
            FPDFBitmap_CreateEx(w,h,FPDFBitmap_BGRA,bgra.data(),w*4));
        if (!bitmap) return failure("PDFium bitmap allocation failed", 7);
        FPDFBitmap_FillRect(bitmap.get(),0,0,w,h,0xffffffff);
        FPDF_RenderPageBitmap(bitmap.get(),page.get(),0,0,w,h,0,FPDF_ANNOT);
        // The page has an opaque white paper background.
        for (size_t i=3; i<bgra.size(); i+=4) bgra[i]=255;
        std::unique_ptr<FILE, decltype(&fclose)> out(_wfopen(argv[6], L"wb"), fclose);
        if (!out || fwrite(bgra.data(),1,bgra.size(),out.get()) != bgra.size() ||
            fflush(out.get()) != 0) return failure("Cannot write PDF pixel buffer", 8);
        if (fclose(out.release()) != 0) return failure("Cannot close PDF pixel buffer", 8);
        std::cout << count << " " << ow << " " << oh << " " << w << " " << h << std::endl;
        return 0;
    } catch (const std::exception& e) {
        std::cerr << "PDFium worker: " << e.what() << std::endl;
        return 9;
    } catch (...) {
        return failure("PDFium worker error", 9);
    }
}
