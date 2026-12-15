// Windows 10/11 native PDF renderer. This process handles just one page;
// neither WinRT nor the PDF parser is loaded by the image viewer itself.
#define NOMINMAX
#include <windows.h>
#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.Data.Pdf.h>
#include <winrt/Windows.Graphics.Imaging.h>
#include <winrt/Windows.Storage.h>
#include <winrt/Windows.Storage.Streams.h>
#include <algorithm>
#include <cmath>
#include <cstdlib>
#include <iostream>
#include <string>
#include <utility>

using namespace winrt;
using namespace Windows::Data::Pdf;
using namespace Windows::Storage;
using namespace Windows::Graphics::Imaging;

int wmain(int argc, wchar_t** argv) {
    if (argc != 7) return 2;
    try {
        init_apartment(apartment_type::multi_threaded);
        auto file = StorageFile::GetFileFromPathAsync(argv[1]).get();
        auto pdf = PdfDocument::LoadFromFileAsync(file).get();
        const auto index = std::stoul(argv[2]);
        const auto count = pdf.PageCount();
        if (index >= count) return 3;
        auto page = pdf.GetPage(index);
        const auto size = page.Size();
        if (!std::isfinite(size.Width) || !std::isfinite(size.Height) ||
            size.Width <= 0 || size.Height <= 0) return 4;

        const auto fullLimit = std::clamp(std::stoul(argv[3]), 1ul, 6000ul);
        const auto widthLimit = std::clamp(std::stoul(argv[4]), 1ul, fullLimit);
        const auto heightLimit = std::clamp(std::stoul(argv[5]), 1ul, fullLimit);
        auto dims = [&](unsigned long w, unsigned long h) {
            const double scale = std::min(double(w) / size.Width, double(h) / size.Height);
            return std::pair<uint32_t,uint32_t>{
                uint32_t(std::clamp(std::lround(size.Width * scale), 1l, long(w))),
                uint32_t(std::clamp(std::lround(size.Height * scale), 1l, long(h)))};
        };
        const auto [ow, oh] = dims(fullLimit, fullLimit);
        const auto [w, h] = dims(widthLimit, heightLimit);
        PdfPageRenderOptions opts;
        opts.DestinationWidth(w);
        opts.DestinationHeight(h);
        opts.BitmapEncoderId(BitmapEncoder::PngEncoderId());
        // The caller creates a private, empty output file.
        auto output = StorageFile::GetFileFromPathAsync(argv[6]).get();
        auto stream = output.OpenAsync(FileAccessMode::ReadWrite).get();
        page.RenderToStreamAsync(stream, opts).get();
        stream.FlushAsync().get();
        stream.Close();
        page.Close();
        std::cout << count << " " << ow << " " << oh << " " << w << " " << h << std::endl;
        return 0;
    } catch (const hresult_error& e) {
        std::cerr << "Windows PDF renderer HRESULT 0x" << std::hex
                  << static_cast<unsigned long>(e.code().value) << std::endl;
        return 5;
    } catch (...) {
        return 6;
    }
}
