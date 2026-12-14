# 在 IP 管理中导入 Clash

给单机 Docker 部署使用。Sub2API 和 Mihomo 共享一个 Docker 网络。只有应用需要访问控制套接字。Mihomo 不映射到宿主机端口，未选择代理的账号仍走原有线路。

## 首次部署

使用独立 Compose 项目。将 `MIHOMO_STATE` 设置为应用数据卷内 `mihomo` 子目录在宿主机上的绝对路径，`SUB2API_NETWORK` 为应用所在的 Docker 网络。容器内数据根目录取 `DATA_DIR`，默认 `./data`。官方部署的应用进程使用 UID 1000。

在此目录下执行以下命令。已有配置时保留原文件，不要再次复制初始模板。

```sh
set -eu
: "${MIHOMO_STATE:?}" "${SUB2API_NETWORK:?}"
install -d -m 0700 -o 1000 -g 1000 "$MIHOMO_STATE" "$MIHOMO_STATE/run"
if [ ! -e "$MIHOMO_STATE/config.json" ]; then
  install -m 0600 -o 1000 -g 1000 config.json "$MIHOMO_STATE/config.json"
fi
docker compose -p sub2api-clash up -d
curl --unix-socket "$MIHOMO_STATE/run/control.sock" http://localhost/version
```

## 导入与使用

1. 管理员登录，在 IP 管理中选择「导入 Clash」。上传不超过 2 MiB 的 YAML，或输入返回相同内容的 HTTPS 订阅链接。提取顶层 `proxies` 数组和匹配的 TCP DNS 规则，忽略路由规则、监听器、外部控制和远程 provider。仅含 provider 引用、Base64 订阅或分享链接的内容请先转换为带具体节点的 Clash YAML。
2. 预览有效期为 10 分钟，同一管理员再次预览会替换前一次。按名称或协议筛选，每次最多选 100 个。相同节点参数复用代理，改变参数会生成独立代理。导入操作不会修改任何账号。总计最多保留 1000 个监听器。
3. 在 IP 管理里测试代理并核对出口。编辑上游账号，在代理选择器中选择对应的 Clash 节点。要淘汰一个节点，先解除所有绑定，再删除代理。
4. 支持常用的 SS、SSR、VMess、VLESS、Trojan、Hysteria、Hysteria2、TUIC、AnyTLS、HTTP 和 SOCKS5 参数。自定义插件、证书文件、跳过证书验证和链式代理不适用。仅支持公网节点。订阅链接仅在预览时读取，导入时解析并固定经过检查的 IP。服务商更换域名对应的 IP 后，重新导入相同节点即可刷新地址，保留原端口和账号绑定。不会自动刷新。

## 订阅指定的 DNS

使用可信来源的完整配置。开启 `dns.enable` 时，导入器支持 `dns.nameserver-policy` 中的精确域名和 `+.example.com` 后缀规则，精确域名优先，其次匹配最长后缀。支持单个 `tcp://主机:端口` 或仅含该值的列表，端口默认为 53。其他类型和未匹配的节点沿用系统解析。

导入时通过系统 DNS 解析指定的解析服务器，检查公网地址后只向它查询匹配的所选节点域名。普通 TCP DNS 查询不加密。解析失败或返回非公网地址时终止导入。订阅下载、账号流量与全局 DNS 设置不受此规则影响，解析服务器地址不写入网关配置。

对于匹配订阅策略的节点，每次 TCP DNS 查询最多等待 5 秒，包含建立连接的时间。单个节点的总解析时间上限为 10 秒，包含解析服务器地址的查询及重试。取消导入请求时会同时关闭查询连接。

## 备份与故障处理

配置文件包含所选节点和内部 SOCKS 认证信息，应和数据库一起私下备份，禁止公开或提交。仅备份 `config.json`，不复制运行时套接字。恢复时同时核对数据库对应代理，确保应用和 Mihomo 可以访问同一个配置目录。不要给多个站点共用此目录。

导入时应用通过 Unix 套接字加载新配置，并验证新增端口的 SOCKS 认证，再保存文件和提交数据库。若提示需要检查网关，请核对磁盘配置、运行状态和备份。移除服务前检查所有绑定，停用 Mihomo 会中断经它转发的请求。已有绑定时回滚应用请保留 Mihomo 运行。
