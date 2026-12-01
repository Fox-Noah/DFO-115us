# 资源作者所用的NPK工具扩展

正式所有者是DNF通用工具npkutil的cmd/npkutil/appendframes.go，本目录为随本批成品交付的依赖源码。公共命令分派增加case "append-frames": return cmdAppendFrames(args)，然后沿npkutil模块正常go build；PNG与IMG的所有解码、帧保存和V2写出仍由同一官方工具库承担，不另造解析器。

本批调用接口为append-frames <base.npk> <base.img> -map frames.json -out numbers.img，清单每项为png、base_x、base_y。只在现役85帧后增加12帧，不改已有索引。build_resources.py沿原生工具完成NPK替换及NpkIndex定向同步；重新生成已扩展97帧的资源时只替换85～96。运行发布件直接使用已部署NPK与索引，不要求用户运行此工具。
