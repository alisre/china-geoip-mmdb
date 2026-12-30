# TODO

提升 IP 定位精度的遗留工作。背景和结论记录在此，下次可直接接着做。

## 当前状态（截至 commit bc6e36f）

- 已完成：`adcode` + `location {latitude, longitude, accuracy_radius}`（`internal/geo`，数据来自 AreaCity `ok_geo.csv.7z`）。
  - 按 区县 → 城市 → 省 逐级回退匹配；GCJ-02 转 WGS-84；`accuracy_radius` = 行政区等面积圆半径（km）。
  - 上游省/市/区组合按行数 99.8% 能与 AreaCity 名称精确匹配。重庆区县路径为「重庆市 重庆城区 XX区」；`city_from_province` 补成「重庆市」的记录会回退到省级（预期行为）。
- 上游 ip2region（GeoCN）IPv4 精度基线：
  - 按行数：城市 97.7%，区县 91.5%。
  - **按地址数：城市 82.8%，区县仅 52.0%**（大网段多只到省/市），这是主要提升方向。
- 结论：免费数据做不到街道级（动态地址池、CGNAT、移动网络省会出口）；只有企业专线/教育网/IDC 网段能通过机构名接近楼宇级。

## 本次改动的收尾项（优先做）

- [x] **真实数据构建验证**（2026-12-30）：构建 7s 通过，8000 次抽样校验通过；MMDB 8.9MB → 9.2MB；加载 3257 个行政区。
  - `geo precision` 基线（按地址占比）：
    - IPv4：区县 51.91%，城市 46.09%，省 1.95%，无 0.05%。
    - IPv6：区县 0.60%，城市 25.99%，省 3.76%，**无 69.65%**——上游 1194 行 IPv6 只有国家、没有省份（如 `240e::` 电信大段、`2001:250::` 教育网），不是匹配问题。
  - 示例：`114.114.114.114` → 江苏省南京市，adcode 320100，accuracy_radius 46km。
- [ ] **IPv6 定位缺口（按地址 70% 无省份）**：考虑用其他数据源（如 dbip-city-lite、GeoLite2-City 的 IPv6、或按 BGP 前缀所属省级运营商 ASN 推断省份）补齐；可并入下方「多源投票」。
- [ ] 在 `config.yaml` `validate.checks` 中加入 `adcode` 回归用例（从真实构建中挑几个稳定的区县级 IP）。
- [ ] **更新 README.md**：
  - 「需要 Go 1.24+」→ Go 1.27.5+。
  - 输出结构示例：补充 `adcode`、`location`。
  - 数据源表：补充 AreaCity `ok_geo.csv.7z`（MIT）及 `make download-geo`。
  - Nginx 示例：补充 `$geoip_adcode adcode; $geoip_lat location latitude; $geoip_lon location longitude; $geoip_radius location accuracy_radius;`。
  - 许可章节：AreaCity 为 MIT；坐标已由 GCJ-02 转为 WGS-84。
  - 目录章节：补充 `internal/geo`。
- [ ] 确认 CI 的 `ubuntu-latest` + `setup-go`（`go-version-file: go.mod`）能安装 Go 1.27.5，且新增的 16MB 下载稳定。

## 后续优化项（按收益排序）

1. **多源投票，提升按地址的区县覆盖率（当前 52%）**
   - 仅在省/市一致时补齐或升级到区县；增加 `confidence`/`sources` 可信度字段。
   - 候选数据源：纯真 qqwry（`metowolf/qqwry.dat`、`nmgliangwei/qqwry`、`FW27623/qqwry`；解析可参考 `zu1k/nali`）、`lionsoul2014/ip2region`、`sapics/ip-location-db`（dbip-city-lite / geolite2-city CSV）。
   - 实现思路：复用 `internal/merge` 的双指针网段交集（类似 `Tag`）；先用 AreaCity 路径 / adcode 统一名称再比较。
   - **先核对许可**：纯真、IPIP 免费版限制再分发；DB-IP 需署名；GeoLite2 需遵守 EULA。
2. **低精度网段标记**：移动网络、大网段（如大于 /16）及只到省级的结果，加 `precision` 字段或放大 `accuracy_radius`，避免把省会出口当成真实位置。
3. **机构信息（最接近楼宇级）**：解析 qqwry 第二字段（学校/楼宇/网吧等）或 APNIC `apnic.db.inetnum.gz` 的 `descr`/`netname`，写入 `org` 字段；可选再地理编码成坐标。
4. **精度评测基准**：建立已知位置的 IP 样本集，增加类似 `-verify-geo` 的命令，按省/市/区县统计准确率，量化每次数据源变更的效果。
5. **小项**：
   - `subdivisions[0].iso_code`（CN-GD 等，按 adcode 前两位映射）和英文名，兼容 GeoIP2 工具。
   - 上游约 66 种国家为「中国」但省/市异常的组合（外国地名、省市不符，如「广西壮族自治区|长春市」）：做日志统计或过滤。
   - 可选用 AreaCity `ok_data_level4.csv` 补乡镇/街道名（仅当数据源提供街道信息时有意义，当前上游没有）。

## 参考

- AreaCity：https://github.com/xiangyuecn/AreaCity-JsSpider-StatsGov（`ok_geo.csv` 字段：id,pid,deep,name,ext_path,geo,polygon；GCJ-02）
- 上游数据：https://github.com/ljxi/GeoCN 、https://github.com/fa1seut0pia/ip2region-xdb
- 行政区划代码：https://github.com/modood/Administrative-divisions-of-China
