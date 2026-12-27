# 新車機安裝 SOP

## 伺服器部署一次

使用本專案 Dockerfile 重建 API。映像包含 Linux ARM64 程式與安裝腳本，無需掛載外部目錄。
API_PUBLIC_BASE_URL 需為車機可連線的 HTTPS 根網址。MEDIA_SERVER_RTSP_URL 預設取 STREAM_PUBLIC_BASE_URL 的主機名稱及 TCP 8554。
若串流網域經由僅代理 HTTPS 的服務，請在 Compose 的 .env 指定可直連的 MEDIA_SERVER_RTSP_URL=rtsp://實際主機:8554。
部署時沿用目前線上的 Compose 覆寫檔。確認 admin 可以下載套件。

## 每台新車

1. 使用 Ubuntu ARM64、systemd 和 NetworkManager，接好 AHD、GPS。確認時間正確、可上網安裝缺少的 Ubuntu 套件。
2. Admin 建立 Truck，確認要推流的鏡頭開關，在該車按「產生安裝套件」。每台車只用自己的檔案，24 小時內註冊。重新簽發可能撤銷舊車機憑證。
3. 將壓縮檔複製到車機。終端機切到檔案所在的資料夾，將下方 2 換成實際下載的編號。

```bash
(
  set -e
  dest=$(mktemp -d)
  tar -xzf truck-2-installer.tar.gz -C "$dest"
  cd "$dest"
  sudo bash install.sh
)
```

4. 需要 Wi-Fi 時按 y 並輸入 SSID，依 nmcli 提示輸入密碼。已有網路直接按 Enter。
5. 等候約 10 秒，在 admin 確認註冊和回報。檢查已開啟的鏡頭預覽及單鏡頭直播都有動態畫面，GPS 定位時間有更新。確認重開機後自動恢復。驗收完清除安裝包和解壓資料。
6. 控制服務依平台設定管理 camera-agent@cam01 到 cam08，勿另啟 camera-agent.service。GPS 預設讀 /dev/ttyUSB1，控制埠 /dev/ttyUSB2。若設備對應不同，在安裝前修改 config 內的設定。

## 預設串流設定

新安裝的主串流為 480p、10 fps、800 kbps，副串流為 360p、4 fps、150 kbps；
與舊有 480p／8 fps 設定相比提高流暢度，但低於原先 720p／12 fps 預設。
在多車、多鏡頭環境驗證後，可依畫質和網路容量調整設定。每路位元率為編碼
目標，實際傳輸量會因影像內容和通訊協定而變動。

## 錄影時間與既有車機更新

camera-agent 使用原始影像管線，FFmpeg 依收到影格的實際時間建立時間戳，
減少擷取掉幀造成錄影時間持續落後。時間戳以車機系統時鐘為準；影格率
不足時影像可能重複，無法補回未擷取的內容，系統時間大幅跳動仍需留意。

管理後台產生的安裝包包含此版本的 camera-agent。已安裝的車機不會因伺服器
更新而自動更新；需在維護時段另行更新車機程式，並驗證直播、錄影與時間同步。
請勿為更新程式而覆蓋既有註冊憑證。此安裝包僅供首次註冊，不能直接用來
升級已註冊的車機；對已註冊車機重新簽發安裝包時，撤銷現有憑證會立即影響
目前的連線，不應只為了取得新版程式而操作。

## 排查

```bash
systemctl is-active vehicle-agent gps-agent
systemctl list-units 'camera-agent@*.service'
sudo journalctl -u vehicle-agent -u gps-agent -u camera-agent@cam01 -n 50 --no-pager
```

服務回報啟動後仍需確認畫面與 GPS。分享紀錄前遮蔽憑證。若註冊後啟動失敗，先排除日誌中的問題，再執行 sudo systemctl enable --now vehicle-agent gps-agent，沿用既有憑證。

## Source

Agent sources are based on CelineH486/vehicle-agent commit 71463c16b5663d95019975bafdf2eddd0d70d403 with explicit device mapping for managed cameras. Sync and retest when updating the vehicle protocol.

# Snapshot overview and sub-streams

The camera overview requests a shared in-memory snapshot of each main stream
while it is open. Snapshots are generated on demand at most once per minute per
camera and expire in memory; they are not recordings. The API container needs
FFmpeg and access to `mediamtx:8554`. Snapshot capture is limited to two
concurrent jobs; initial images can take longer when many cameras are opened.

New installer configurations set `CAMERA_SUB_ENABLED=false` so only the main
stream is published. Older configurations without this setting keep publishing
both streams for compatibility. Deploy and validate the snapshot-enabled API
and overview before updating vehicles. Existing registered vehicles require a
separately planned agent/config update; reissuing installer credentials is not
an upgrade procedure. Set `CAMERA_SUB_ENABLED=true` and restart the relevant
camera services to restore sub-streams where supported.
