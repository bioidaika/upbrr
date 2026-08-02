# Tham số dòng lệnh upbrr

Tài liệu này mô tả các command, option và alias đang có trong phiên bản hiện tại của `upbrr`. Có thể kiểm tra lại trực tiếp bằng:

```powershell
upbrr --help
upbrr serve --help
upbrr api-token create --help
```

## Quy ước sử dụng

Cú pháp upload chính:

```text
upbrr [options] <input path>...
```

Ví dụ trên Windows:

```powershell
.\upbrr-windows-amd64.exe --trackers VMF,NETHD --source BluRay "D:\Releases\Example.Release.2026.1080p.REMUX-GRP"
```

- Option dài dùng hai dấu gạch, chẳng hạn `--unattended`.
- Alias ngắn dùng một dấu gạch, chẳng hạn `-ua`.
- Các đường dẫn có dấu cách nên được đặt trong dấu nháy kép.
- Option kiểu boolean chỉ cần xuất hiện để bật, không cần thêm `true`.
- Nên đặt option trước đường dẫn input để câu lệnh dễ đọc, dù parser hiện tại cũng hỗ trợ nhiều option nằm sau đường dẫn.
- `REMUX` là **release type**; `BluRay`, `HDDVD`, `DVD`, `WEB-DL`... là **source**. Không nên dùng hai khái niệm này thay cho nhau.

## 1. Cấu hình và quản trị ứng dụng

| Option | Giá trị | Tác dụng |
|---|---:|---|
| `--config`, `-config` | đường dẫn | Chọn file cấu hình YAML thay cho cấu hình mặc định. |
| `--export-config`, `-export-config` | đường dẫn | Xuất cấu hình đang lưu trong SQLite thành file YAML rồi thoát. |
| `--export-config-plaintext`, `-export-config-plaintext` | không | Xuất cả secret dưới dạng plain text. Chỉ dùng cùng `--export-config`; cần bảo vệ file được tạo. |
| `--import-config`, `-import-config` | đường dẫn | Nhập cấu hình từ `.py`, `.yaml`, `.yml` hoặc `.json` rồi thoát. |
| `--create-auth`, `-create-auth` | không | Tạo `web-auth.json` cạnh database đang hoạt động rồi thoát. |
| `--version`, `-version` | không | In phiên bản chương trình rồi thoát. |
| `--cleanup`, `-cleanup` | không | Xóa toàn bộ dữ liệu release đã lưu trong database rồi thoát. Đây là thao tác phá hủy dữ liệu. |

Ví dụ xuất cấu hình không chứa secret plain text:

```powershell
.\upbrr-windows-amd64.exe --export-config ".\upbrr-export.yaml"
```

## 2. Điều khiển workflow upload

| Option | Alias | Giá trị | Tác dụng |
|---|---|---:|---|
| `--queue` | — | thư mục | Quét và xử lý các item trong một thư mục hàng đợi. |
| `--limit-queue` | `-lq` | số nguyên | Giới hạn số item lấy từ queue. `0` nghĩa là không áp giới hạn bổ sung. |
| `--site-check` | `-sc` | không | Chạy luồng tìm kiếm/kiểm tra tracker nhưng không upload. |
| `--site-upload` | `-su` | tracker | Chỉ chạy luồng upload cho một tracker cụ thể; tracker này thay thế danh sách `--trackers` trong request. |
| `--debug` | — | không | Bật debug workflow. Không submit thật lên tracker, nhưng client injection vẫn có thể chạy; dùng `--no-seed` nếu cũng muốn tắt injection. |
| `--log-level` | — | chuỗi | Đặt log level cho lần chạy: `error`, `warn`, `info`, `debug` hoặc `trace`. |
| `--upload-only` | — | không | Upload bằng metadata cache đã chuẩn bị trước đó, không thực hiện lại toàn bộ quá trình thu thập metadata. |
| `--delete-tmp` | `-dtmp` | không | Xóa dữ liệu database đã lưu của từng input trước khi upload, buộc chuẩn bị lại. |
| `--unattended` | `-ua` | không | Chế độ hoàn toàn không prompt. Thiếu dữ liệu bắt buộc hoặc cần quyết định toàn cục sẽ làm workflow dừng với lỗi rõ ràng. |
| `--unattended_confirm` | `-uac` | không | Dùng mặc định unattended nhưng cho phép prompt/xác nhận hoặc nhập liệu bắt buộc. |

`-ua` và `-uac` không nên dùng cùng nhau. Nếu cả hai xuất hiện, parser hiện tại ưu tiên hành vi `unattended_confirm`.

Ví dụ chạy tự động hoàn toàn:

```powershell
.\upbrr-windows-amd64.exe -ua --trackers VMF "D:\Releases\Example.Release.2026.1080p-GRP"
```

## 3. Chọn tracker

| Option | Alias | Giá trị | Tác dụng |
|---|---|---:|---|
| `--trackers` | `-tk` | danh sách CSV | Chỉ định các tracker đích, ví dụ `VMF,NETHD`. |
| `--trackers-remove` | `-rtk` | danh sách CSV | Loại các tracker khỏi danh sách hiệu lực. |

Tên tracker được chuẩn hóa không phân biệt chữ hoa/thường. Khả năng chạy thực tế còn phụ thuộc cấu hình, authentication và policy của từng tracker.

## 4. ID hoặc URL torrent nguồn theo tracker

Các option dưới đây cung cấp torrent ID hoặc URL của một bản đã có trên tracker. Chúng được dùng làm nguồn metadata/evidence cho tracker tương ứng, không phải danh sách tracker cần upload.

| Option | Giá trị |
|---|---:|
| `--ptp` | PTP torrent ID hoặc URL |
| `--blu` | BLU torrent ID hoặc URL |
| `--aither` | Aither torrent ID hoặc URL |
| `--lst` | LST torrent ID hoặc URL |
| `--oe` | OE torrent ID hoặc URL |
| `--hdb` | HDB torrent ID hoặc URL |
| `--btn` | BTN torrent ID hoặc URL |
| `--bhd` | BHD torrent ID hoặc URL |
| `--ulcx` | ULCX torrent ID hoặc URL |

Ví dụ:

```powershell
.\upbrr-windows-amd64.exe --blu "https://example.invalid/torrents/123" "D:\Releases\Example.Release.2026"
```

## 5. Ghi đè release name và metadata đặt tên

Các option trong phần này ghi đè dữ liệu được parser/metadata service phát hiện. Chỉ nên đặt giá trị phản ánh đúng content thực tế.

| Option | Alias | Giá trị | Tác dụng |
|---|---|---:|---|
| `--category` | `-c` | chuỗi | Ghi đè category, thường là `MOVIE` hoặc `TV`. |
| `--type` | `-t` | chuỗi | Ghi đè release type, ví dụ `REMUX`, `ENCODE`, `WEBDL`. |
| `--source` | — | chuỗi | Ghi đè medium/source, ví dụ `BluRay`, `HDDVD`, `DVD`, `WEB-DL`. |
| `--resolution` | `-res` | chuỗi | Ghi đè độ phân giải, ví dụ `1080p`, `2160p`. |
| `--tag` | `-g` | chuỗi | Ghi đè group tag. Có thể nhập có hoặc không có dấu `-` tùy dữ liệu đầu vào; naming sẽ chuẩn hóa theo policy. |
| `--service` | `-serv` | chuỗi | Ghi đè streaming service, ví dụ tên nền tảng phát hành WEB. |
| `--distributor` | `-dist` | chuỗi | Ghi đè nhà phát hành/distributor, chủ yếu hữu ích cho disc. |
| `--original-language` | `-ol` | chuỗi | Ghi đè ngôn ngữ gốc. |
| `--edition` | `-repack` | chuỗi | Ghi đè chuỗi edition/repack dùng trong tên release. `-repack` là alias lịch sử của cùng trường này. |
| `--season` | — | chuỗi | Ghi đè season, ví dụ `S01`. |
| `--episode` | — | chuỗi | Ghi đè episode, ví dụ `E03`. |
| `--episode-title` | `-manual-episode-title`, `-met` | chuỗi | Ghi đè tên tập. |
| `--manual-year` | `-year` | số nguyên | Ghi đè năm trong tên release. |
| `--daily` | — | ngày | Đặt ngày phát sóng cho daily episode. Nên dùng định dạng ngày mà metadata workflow đang chấp nhận. |
| `--region` | `-reg` | chuỗi | Ghi đè region của disc. |
| `--no-season` | — | không | Loại season và episode khỏi release name được tạo. |
| `--no-year` | — | không | Loại năm khỏi release name. |
| `--no-aka` | — | không | Loại alternate title/AKA khỏi release name. |
| `--no-tag` | — | không | Loại group tag khỏi release name. |
| `--no-edition` | — | không | Loại edition khỏi release name. |
| `--no-dub` | — | không | Loại nhãn dubbed khỏi phần audio trong release name. |
| `--no-dual` | — | không | Loại nhãn dual-audio khỏi phần audio trong release name. |
| `--dual-audio` | — | không | Buộc thêm nhãn dual-audio vào phần audio trong release name. |

Ví dụ sửa một REMUX bị thiếu source:

```powershell
.\upbrr-windows-amd64.exe --type REMUX --source BluRay "D:\Releases\Example.Release.2026.1080p.REMUX-GRP"
```

`--source BluRay` chỉ nên dùng khi medium thực sự là Blu-ray; codec như AVC hoặc audio DTS-HD MA không đủ để tự khẳng định source.

## 6. Ghi đè external metadata ID

| Option | Giá trị | Tác dụng |
|---|---:|---|
| `--tmdb` | ID/giá trị TMDB | Ghi đè TMDB identity. Một số dạng input có thể đồng thời cung cấp thông tin category. |
| `--imdb` | ID/giá trị IMDb | Ghi đè IMDb identity. Có thể dùng dạng có tiền tố `tt` theo parser hiện hành. |
| `--mal` | số nguyên | Ghi đè MyAnimeList ID. |
| `--tvdb` | số nguyên | Ghi đè TVDB ID. |
| `--tvmaze` | số nguyên | Ghi đè TVmaze ID. |

Giá trị `0` hoặc option không xuất hiện thường được hiểu là không ghi đè. Việc tracker có yêu cầu một provider ID cụ thể hay không phụ thuộc policy của tracker đó.

## 7. Duplicate check và tracker-specific override

| Option | Alias | Giá trị | Tác dụng |
|---|---|---:|---|
| `--skip-dupe-check` | `-sdc` | không | Bỏ duplicate check. Dùng thận trọng vì có thể upload trùng. |
| `--skip-dupe-asking` | `-sda` | không | Bỏ câu hỏi tương tác về duplicate; khác với việc không chạy duplicate check. Cách xử lý tiếp theo vẫn theo workflow/policy hiện hành. |
| `--double-dupe-check` | `-ddc` | không | Yêu cầu chế độ kiểm tra duplicate bổ sung/hai lần ở những luồng hỗ trợ. |
| `--foreign` | — | không | Đánh dấu release TIK là foreign. |
| `--opera` | — | không | Đánh dấu release TIK là opera hoặc musical. |
| `--asian` | — | không | Đánh dấu release TIK là Asian. |
| `--disctype` | — | chuỗi | Ghi đè disc type dành cho TIK. |
| `--commentary` | `-mc` | không | Đánh dấu release có commentary audio. |
| `--personalrelease` | `-pr` | không | Đánh dấu là personal release. |
| `--stream` | `-st` | không | Đánh dấu stream optimized. |
| `--webdv` | — | không | Đánh dấu WEB-DV. |
| `--not-anime` | — | không | Buộc workflow không coi release là anime. |
| `--anon` | `-a` | không | Yêu cầu upload anonymous ở tracker hỗ trợ. |
| `--draft` | `-dr` | không | Gửi upload vào drafts ở tracker hỗ trợ. |
| `--modq` | `-mq` | không | Chọn moderator queue ở tracker hỗ trợ. |
| `--channel` | `-ch` | chuỗi | Ghi đè channel của SPD. |

Tracker có thể bỏ qua option không được site hỗ trợ hoặc chặn khi giá trị không hợp lệ.

## 8. Screenshot, ảnh và description

| Option | Alias | Giá trị | Tác dụng |
|---|---|---:|---|
| `--screens` | `-s` | số nguyên | Số screenshot cần chụp. Nếu không đặt, workflow dùng cấu hình/default hiệu lực. |
| `--manual_frames` | `-mf` | danh sách CSV | Chỉ định các frame number để chụp screenshot. |
| `--comparison` | `-comps` | đường dẫn/CSV | Một thư mục comparison hoặc nhiều đường dẫn phân cách bằng dấu phẩy. |
| `--comparison_index` | `-comps_index` | số nguyên | Chọn comparison chính theo index. |
| `--menu-images` | — | đường dẫn | Dùng thư mục ảnh menu đã chụp thủ công cho disc release. |
| `--get-dvd-menus` | — | không | Tự chụp các menu khác nhau từ DVD `VIDEO_TS`; cần FFmpeg tương thích. |
| `--imghost` | `-ih` | chuỗi | Ghi đè image host dùng trong lần chạy. |
| `--skip-imagehost-upload` | `-siu` | không | Không tự upload ảnh lên image host. Tracker vẫn có thể yêu cầu ảnh hợp lệ để đủ điều kiện upload. |
| `--descfile` | `-df` | đường dẫn | Đọc nội dung description tùy chỉnh từ file local. |
| `--desclink` | `-pb` | URL | Dùng description tùy chỉnh từ một liên kết. |

## 9. Torrent client và tạo torrent

| Option | Alias | Giá trị | Tác dụng |
|---|---|---:|---|
| `--client` | — | tên client | Chọn torrent client thay cho client mặc định. |
| `--qbit-tag` | `-qbt` | chuỗi | Ghi đè tag khi inject vào qBittorrent. |
| `--qbit-cat` | `-qbc` | chuỗi | Ghi đè category khi inject vào qBittorrent. |
| `--force-recheck` | `-frc` | không | Buộc qBittorrent recheck torrent khớp trước bước validation. |
| `--no-seed` | `-ns` | không | Không inject torrent đã upload vào torrent client. |
| `--skip_auto_torrent` | `-sat` | không | Bỏ bước tự tìm torrent hiện có trong torrent client. |
| `--keep-folder` | `-kf` | không | Giữ nguyên folder input thay vì tự chuyển sang xử lý trực tiếp video được chọn trong folder. |
| `--onlyID` | — | không | Chỉ lấy các metadata ID từ tracker theo luồng hỗ trợ. Tên option phân biệt hoa/thường như trong help hiện tại. |
| `--infohash` | `-th`, `-torrenthash` | chuỗi | Ghi đè v1 info hash dùng cho nhận diện/tìm torrent. |
| `--max-piece-size` | `-mps` | số nguyên | Đặt piece size tối đa khi tạo torrent, đơn vị MiB. `0` để policy tự chọn. |
| `--nohash` | `-nh` | không | Chỉ tái sử dụng torrent có sẵn; không tạo torrent mới. Nếu không tìm thấy torrent phù hợp, workflow sẽ lỗi thay vì hash mới. |
| `--rehash` | `-rh` | không | Buộc tạo torrent mới và hash lại content, không tái sử dụng torrent có sẵn. |

`--nohash` và `--rehash` xung đột và không thể dùng cùng nhau.

Khi inject vào qBittorrent:

- Linked staging có độ ưu tiên cao nhất nếu được cấu hình và chuẩn bị thành công.
- Nếu có cặp `local_path`/`remote_path`, save path được map sang đường dẫn phía qBittorrent.
- Nếu không có mapping hữu dụng, upbrr giả định qBittorrent nhìn thấy cùng filesystem và gửi thư mục cha thực tế của content.
- Với qBittorrent chạy Docker hoặc trên máy khác, nên cấu hình chính xác `local_path`/`remote_path` để tránh gửi đường dẫn local không tồn tại ở client.

## 10. Một số tổ hợp thường dùng

### Upload VMF tự động và không inject client

```powershell
.\upbrr-windows-amd64.exe -ua -tk VMF -ns "D:\Releases\Example.Release.2026.1080p-GRP"
```

### Upload REMUX với source được chỉ định rõ

```powershell
.\upbrr-windows-amd64.exe -uac -tk VMF,NETHD --type REMUX --source BluRay "D:\Releases\Example.Release.2026.1080p.REMUX-GRP"
```

### Chỉ kiểm tra tracker, không upload

```powershell
.\upbrr-windows-amd64.exe -sc -tk VMF,NETHD "D:\Releases\Example.Release.2026.1080p-GRP"
```

### Debug payload nhưng không inject client

```powershell
.\upbrr-windows-amd64.exe --debug --no-seed -tk VMF "D:\Releases\Example.Release.2026.1080p-GRP"
```

### Xử lý tối đa năm item từ queue

```powershell
.\upbrr-windows-amd64.exe --queue "D:\UploadQueue" --limit-queue 5
```

## 11. Lệnh chạy WebUI

Cú pháp:

```text
upbrr serve [options]
```

Mặc định lần đầu là `localhost:7480` và tự mở trình duyệt. Cấu hình đã lưu trong `web-config.json` hoặc environment có thể thay đổi giá trị hiệu lực.

| Option | Giá trị | Tác dụng |
|---|---:|---|
| `--config`, `-config` | đường dẫn | Chọn file cấu hình YAML. |
| `--addr`, `-addr` | `host:port` | Đặt host và port cùng lúc, ví dụ `0.0.0.0:7480`. Không dùng cùng `--host` hoặc `--port`. |
| `--host`, `-host` | host | Địa chỉ bind. `localhost` chỉ cho máy local; `0.0.0.0` cho phép interface mạng khác truy cập nếu firewall cho phép. |
| `--port`, `-port` | số nguyên | Cổng lắng nghe của WebUI. |
| `--base-url`, `-base-url` | URL/path | External URL hoặc subpath khi dùng reverse proxy, ví dụ `https://example.test/upbrr/` hoặc `/upbrr/`. |
| `--persist-listen`, `-persist-listen` | không | Lưu host và port hiệu lực vào `web-config.json`. |
| `--persist-web-config`, `-persist-web-config` | không | Lưu các thiết lập serve được cung cấp vào `web-config.json`. |
| `--dev-no-auth`, `-dev-no-auth` | không | Tắt web authentication cho development. Chỉ được phép bind vào loopback như `localhost`, `127.0.0.1` hoặc `::1`. |

Ví dụ cho phép truy cập từ LAN và lưu địa chỉ listen:

```powershell
.\upbrr-windows-amd64.exe serve --host 0.0.0.0 --port 7480 --persist-listen
```

Không dùng `--dev-no-auth` cùng `--host 0.0.0.0`; chương trình sẽ từ chối để tránh mở WebUI không xác thực ra mạng.

## 12. Quản lý API token

### Tạo token

```text
upbrr api-token create [options]
```

| Option | Giá trị | Tác dụng |
|---|---:|---|
| `--config`, `-config` | đường dẫn | Chọn file cấu hình/database hiệu lực. |
| `--name`, `-name` | chuỗi | Tên dễ nhận biết dành cho operator. |
| `--owner`, `-owner` | chuỗi | Khóa cô lập workflow owner của token. |
| `--scopes`, `-scopes` | danh sách CSV | Danh sách API scope được cấp cho token. |

Token secret thường chỉ nên được lưu ở nơi an toàn và không đưa vào log, issue hoặc shell history dùng chung.

### Liệt kê token

```powershell
.\upbrr-windows-amd64.exe api-token list [--config ".\config.yaml"]
```

Lệnh này chỉ có option `--config`.

### Thu hồi token

```powershell
.\upbrr-windows-amd64.exe api-token revoke [--config ".\config.yaml"] <token-id>
```

`<token-id>` là ID của token cần thu hồi, không phải token secret.

## 13. Ghi chú về alias

Các cặp dưới đây là cùng một option và ghi vào cùng giá trị nội bộ:

```text
-lq  = --limit-queue
-sc  = --site-check
-su  = --site-upload
-tk  = --trackers
-rtk = --trackers-remove
-dtmp = --delete-tmp
-ua  = --unattended
-uac = --unattended_confirm
-sdc = --skip-dupe-check
-sda = --skip-dupe-asking
-ddc = --double-dupe-check
-ns  = --no-seed
-sat = --skip_auto_torrent
-kf  = --keep-folder
-nh  = --nohash
-rh  = --rehash
```

Để xem danh sách do chính binary đang chạy cung cấp, luôn ưu tiên:

```powershell
.\upbrr-windows-amd64.exe --help
```
