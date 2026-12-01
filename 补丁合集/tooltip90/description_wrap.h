#pragma once
#include <string_view>
#include <vector>

namespace tooltip90_description {
inline bool Chinese(std::wstring_view text) {
    for (const auto c:text) if(c>=0x2e80 && c<=0x9fff) return true;
    return false;
}
inline bool Prose(std::wstring_view text) {
    return text.find_first_of(L"\r\n，。；")!=text.npos || text.find(L"\\n")!=text.npos;
}
// These are source effect boundaries, before any width-dependent layout.
inline std::vector<std::wstring_view> Paragraphs(std::wstring_view text) {
    std::vector<std::wstring_view> out;
    std::size_t begin{};
    for(std::size_t i=0;i<=text.size();++i) {
        const bool escaped=i+1<text.size() && text[i]==L'\\' && text[i+1]==L'n';
        if(i!=text.size() && text[i]!=L'\r' && text[i]!=L'\n' && !escaped) continue;
        auto part=text.substr(begin,i-begin);
        while(!part.empty() && (part.front()==L' ' || part.front()==L'\t'))part.remove_prefix(1);
        while(!part.empty() && (part.back()==L' ' || part.back()==L'\t'))part.remove_suffix(1);
        if(!part.empty())out.push_back(part);
        if(escaped)++i;
        begin=i+1;
    }
    return out;
}
}
