# Self-Service / Truck Management Test Plan

本文件依目前 Repository 的 Go API、Flutter 程式、既有測試及 `openspec/changes/add-self-service-vehicle-management/` 整理。最初版本只作測試計畫；後續執行結果依證據追加於「本次執行紀錄」，並只更新實際驗證的案例。

## 測試範圍與已知差異

- Super User 由資料庫管理者使用 `db/operations/create_super_user.sql` 建立；一般 User 只能由 Super User 建立，不提供公開註冊。
- Truck 由後端產生 UUID v4 作為內部 `truckId`，並由 PostgreSQL Sequence 分配全域唯一且不可重用的整數 `displayId`。依目前 OpenSpec 與實作，管理者建立 Truck 不輸入 Truck ID、車牌、名稱或顯示序號；新資料的舊 `plate_no` 相容欄位為空字串。所有車機相關畫面以 `Truck-{displayId}` 顯示（例如 `Truck-1`、`Truck-2`），API 操作、路由及推流仍使用原始 UUID `truckId`，Camera 固定為 `cam01`–`cam08`。
- `GET /api/admin/users`、`POST /api/admin/users`、User Email／狀態管理、Truck 查詢／建立／狀態管理，以及 User-Truck 授權的 GET／PUT／DELETE 路由存在。`GET /api/admin/user-truck-authorizations` 可查詢既有關聯，且受 Super User 角色保護；ACL-002 已用隔離 QA API 與實際 Flutter Web 驗證。
- OTP 的 IP 限速數值不是待決事項：OpenSpec Task 1.3 已勾選，正式規則為每 IP 每 10 分鐘最多 5 次，跨 Email 累計；每 Email 每小時最多 5 次且至少間隔 60 秒。此處將缺少的測試資料庫及部署 SMTP 設定列為環境阻礙，不把規則寫成未決。
- WHEP 已有 Basic Auth、User 身分與 Callback 的局部測試；OpenSpec Task 1.1 仍未完成安全 Callback 下的管理端 Session ID 精準 Kick Gate。WHEP Session DELETE 成功不等同管理端精準 Kick 驗收。
- GPS WebSocket 的單一 User 權限撤銷已有 Go loopback 測試，OpenSpec Task 6.2 已勾選；這不代表全系統端到端驗收完成。
- Recording Content 的 Token、權限及一般 Range 回應有 Go 測試；正式 Response Registry、中途撤銷、第二種登記競態與正式錄影來源測試仍未完成（OpenSpec Tasks 1.2、1.7、6.3、6.5）。
- OpenSpec Task 1.3 已決定並實作 OTP IP 限速。Task 3.6 的部署 Gmail/noreply 寄件驗證未完成；Task 7.1–7.5 尚未勾選。不要因本計畫建立而改動 OpenSpec Task 狀態。

## 測試帳號與資料規劃（只規劃，不建立）

使用專用、隔離且可丟棄的 QA 環境。測試資料不得指向正式資料庫、正式車機或真實錄影。

| 別名 | 建議識別資料 | 建立方式與用途 |
| --- | --- | --- |
| Super User | `qa-super@example.com` | 由具資料庫權限的管理者在隔離 QA DB 使用既有 `db/operations/create_super_user.sql` 建立，`account_role=super_user`、`status=active`。密碼由安全管道提供給 SQL 範本使用既有 `crypt(..., gen_salt('bf', 12))` 雜湊；明文不得寫進文件、版控或命令列歷史。 |
| User A | `qa-user-a@example.com` | Super User 透過管理介面建立。套用 QA 部署的 `INITIAL_USER_PASSWORD`；由測試者首次登入後設定個人密碼。 |
| User B | `qa-user-b@example.com` | 同 User A，使用不同 Email 與個人密碼。 |
| Truck A | 建立後取得的 UUID v4 與整數 `displayId` | Super User 透過管理介面建立，不輸入 ID／車牌／名稱／序號；記錄 API 回傳的原始 UUID 與 `displayId`（畫面顯示 `Truck-{displayId}`），Camera 應為 `cam01`–`cam08`。 |
| Truck B | 建立後取得的 UUID v4 與整數 `displayId` | 同 Truck A。測試資料使用合成推流、合成 GPS 與測試錄影。 |

預定授權矩陣：

| 主體 | Truck A | Truck B |
| --- | --- | --- |
| Super User | 管理及觀看所有啟用 Truck | 管理及觀看所有啟用 Truck |
| User A | 授權 | 授權 |
| User B | 授權 | 未授權 |

這組關係用來驗證多對多、User A 對多台 Truck、同一 Truck 授權多位 User，以及解除 A–Truck A 後 B–Truck A 仍有效。Super User 密碼只由 DBA 透過安全設定提供；一般 User 初始密碼由部署設定提供並由 Super User 經內部管道通知。不要在 Test Case 文件記錄任何實際密碼、Token、SMTP 密碼或資料庫連線字串。

### 建立測試資料的執行順序（未執行）

1. 由環境管理者確認使用隔離 QA DB，且其 Schema 已由核准流程準備好；本計畫不執行 Migration、Seed 或 SQL 寫入。
2. DBA 以安全的暫時環境變數提供 Super User Email、顯示名稱及密碼，執行現有 Super User SQL 範本；確認只查核角色與狀態，不輸出 `password_hash`。
3. Super User 登入 `/admin`，建立 User A、User B；從管理清單確認各自 User ID、Email、初始狀態。透過部署者的內部管道通知初始帳密，不在測試文件記錄密碼。
4. User A、User B 各自首次登入並設定個人密碼；保存非秘密的 User ID 作測試資料索引。
5. Super User 建立 Truck A、Truck B；記錄後端回傳的 UUID `truckId`、Sequence 分配的 `displayId` 與 `cam01`–`cam08`，不手動指定 Truck ID 或 `displayId`。
6. Super User 分別授權 A–Truck A、A–Truck B、B–Truck A。由於目前缺少授權關係查詢 API，建立關係可由成功的管理 API 回應及各 User 的可見 Truck 清單交叉確認；不可把 UI 下拉選項當成既有關係清單。
7. 如需串流／GPS／錄影 E2E，僅使用隔離測試 Publisher、合成位置及合成錄影。完成後依 QA 環境維護程序清理本次測試資料；不得接觸正式服務。

## 測試案例

`狀態` 僅使用 `Not Run`、`Pass`、`Fail`、`Blocked`。`Not Run` 代表本次尚未執行；`Blocked` 代表目前有已知前置條件缺失或依賴未完成。下列所有結果均非本次測試結果。

### A. 登入與角色權限

#### AUTH-001 — Super User 與一般 User 登入導覽
- **測試目的：** 確認既有登入方式依全域角色導向管理或監控流程。
- **測試類型：** E2E
- **前置條件：** 隔離 QA API／Web 部署可用；Super User、User A、User B 已建立且啟用。
- **測試帳號及資料：** Super User、User A、User B。
- **操作步驟：** 分別登入；確認 Super User 可進 `/admin`，一般 User 留在既有監控流程；登出後再登入另一角色。
- **預期結果：** 登入成功者取得與其角色相符的導覽；原有登入方式不變。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 尚未準備隔離 QA API 與測試帳號。

#### AUTH-002 — 未登入或錯誤憑證不能取得登入工作階段
- **測試目的：** 確認缺少／錯誤憑證不會取得 API Token。
- **測試類型：** Automated
- **前置條件：** Go 單元測試工具鏈可用。
- **測試帳號及資料：** 不需真實帳號；使用無效憑證測試案例。
- **操作步驟：** 執行登入控制器與 Session 測試，覆蓋 malformed request、未知帳號、錯誤密碼及缺少 Bearer Token。
- **預期結果：** 請求遭拒且不建立有效工作階段；錯誤回應不洩漏秘密。
- **實際結果：** `go test -count=1 ./...` 通過。Session Controller 的 malformed/invalid credentials、unknown user、wrong password 測試及 Auth middleware 測試均通過。
- **狀態：** Pass（Go 單元測試層）。
- **執行準備：** 可在不連接外部服務的情況下執行 Go 單元測試。

#### AUTH-003 — 一般 User 直接呼叫管理 API 遭後端拒絕
- **測試目的：** 證明管理權限由 Go Backend 強制執行，而非只靠 Flutter 隱藏按鈕。
- **測試類型：** Automated / Integration
- **前置條件：** 有 User A 的有效 API Token；管理路由已註冊。
- **測試帳號及資料：** User A；`/api/admin/users`、`/api/admin/trucks` 及授權管理路由。
- **操作步驟：** 以 User A Token 直接呼叫管理讀取及變更端點；另以 Super User Token 執行同一受保護路由的正向對照。
- **預期結果：** User A 所有管理呼叫遭拒；啟用的 Super User 通過角色檢查。
- **實際結果：** `go test -count=1 ./...` 通過；`services/auth_service_test.go` 的 `TestSuperUserMiddleware_RejectsGeneralUser` 與 `TestSuperUserMiddleware_AllowsSuperUser` 通過。未對執行中的 API 做直接 HTTP E2E 呼叫。
- **狀態：** Pass（角色中介層單元測試；不代表 API E2E 已通過）。
- **執行準備：** 角色中介層單元測試可本機執行；對實際路由的驗收需 QA API。

#### AUTH-004 — 一般 User 與 Super User 的 Truck 可見範圍
- **測試目的：** 驗證一般 User 僅能看到授權且啟用的 Truck，Super User 能看到所有啟用 Truck。
- **測試類型：** Integration / E2E
- **前置條件：** 授權矩陣已建立，Truck A/B 啟用，且另有一筆未授權測試 Truck。
- **測試帳號及資料：** Super User、User A、User B；Truck A/B。
- **操作步驟：** 分別呼叫 `GET /api/trucks`；停用一台 Truck 後重查。
- **預期結果：** A 看見 A/B；B 只看見 A；Super User 看見所有啟用 Truck；任何角色均不在一般觀看清單取得停用 Truck。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需隔離資料庫及測試授權資料。

#### AUTH-005 — 後端 Truck 存取政策區分角色與啟用狀態
- **測試目的：** 確認授權判斷同時考慮 User 狀態、Truck 狀態、全域角色與一般 User 授權。
- **測試類型：** Automated
- **前置條件：** Go DB 存取層單元測試可用。
- **測試帳號及資料：** 測試替身中的 `super_user`、`general_user`、enabled/disabled Truck 與 user_trucks 關聯。
- **操作步驟：** 執行 `UserCanAccessTruck` 及存取控制相關 DB 單元測試，覆蓋一般 User 有／無授權、Super User 與停用 Truck。
- **預期結果：** 一般 User 只通過自己的有效授權；Super User 不需 user_trucks 關聯即可通過啟用 Truck；停用 Truck 均拒絕。
- **實際結果：** `go test -count=1 ./...` 通過；`db/self_service_test.go` 的 `TestUserCanAccessTruck_RequiresEnabledTruckAndRoleRules` SQL mock 測試通過。
- **狀態：** Pass（SQL mock 層）。
- **執行準備：** 可本機執行 Go 單元測試。

### B. Super User 管理一般 User

#### USER-001 — Super User 建立一般 User 且不提供公開註冊
- **測試目的：** 確認一般帳號只能由 Super User 建立，初始密碼與首次登入狀態正確。
- **測試類型：** Integration / E2E
- **前置條件：** QA `/admin` 可用；`INITIAL_USER_PASSWORD` 已由安全部署設定提供。
- **測試帳號及資料：** Super User；新 Email `qa-user-a@example.com`。
- **操作步驟：** 從管理介面建立 User；再檢查一般登入頁與 API 是否沒有公開註冊流程。
- **預期結果：** 建立的帳號角色為 `general_user`、啟用且要求首次設定密碼；無公開註冊 API。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需 QA API、管理介面與初始密碼部署設定。

#### USER-002 — 查詢一般 User 清單與狀態
- **測試目的：** 確認 Super User 能取得一般 User 管理資料及帳號狀態。
- **測試類型：** Integration / Manual
- **前置條件：** User A/B 已建立；至少一個帳號已停用。
- **測試帳號及資料：** Super User、User A、User B。
- **操作步驟：** 開啟管理介面的一般 User 清單並呼叫 `GET /api/admin/users`；比對 User ID、Email、顯示名稱及啟用狀態。
- **預期結果：** 清單資料與後端狀態一致；不得顯示密碼、Token 或密碼雜湊。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需 QA API 及測試資料。

#### USER-003 — Super User 管理登入 Email 的範圍
- **測試目的：** 確認 Email 可由 Super User 新增／修改，且不改 User ID、角色、狀態、顯示名稱或授權。
- **測試類型：** Integration / E2E
- **前置條件：** User A 有既有 Truck 授權。
- **測試帳號及資料：** Super User、User A；未被使用的 QA Email。
- **操作步驟：** 更新 User A Email；查詢 User 與授權；以新 Email 登入並測試舊 Email。
- **預期結果：** 新 Email 生效；身分、角色、狀態、顯示名稱與 Truck 關聯保留；舊 Email 不再登入。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需隔離資料庫及有效登入流程。

#### USER-004 — 管理介面不提供管理者代改顯示名稱或重設密碼
- **測試目的：** 確認 Super User 管理功能限於已決定的帳號操作範圍。
- **測試類型：** Manual / E2E
- **前置條件：** 管理介面與 QA API 可用。
- **測試帳號及資料：** Super User、User A。
- **操作步驟：** 檢查 User 管理頁操作項目；直接以 Super User Token 探測不存在的代改顯示名稱／重設密碼管理 API。
- **預期結果：** 介面只提供查詢、建立、Email 管理、停用與重新啟用；不得提供管理者代改顯示名稱或重設密碼端點。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需完整管理介面與 QA API 驗收。

### C. 一般 User 首次登入與個人資料

#### SELF-001 — 首次設定密碼前阻擋受保護功能
- **測試目的：** 確認一般 User 完成首次密碼設定前不能使用監控 API。
- **測試類型：** Automated
- **前置條件：** Go Auth middleware 測試可用。
- **測試帳號及資料：** 測試替身中的 `password_setup_required` User。
- **操作步驟：** 執行首次登入狀態與 Auth middleware 測試，使用未完成首次密碼設定的身份呼叫受保護功能。
- **預期結果：** 受保護功能遭拒，僅允許首次設定密碼所需流程。
- **實際結果：** `go test -count=1 ./...` 通過；`services/auth_service_test.go` 的 `TestAuthMiddleware_BlocksTruckAccessUntilFirstPasswordChange` 通過。
- **狀態：** Pass（Auth middleware 單元測試）。
- **執行準備：** 可本機執行 Go 單元測試。

#### SELF-002 — 首次登入設定密碼後可正常登入
- **測試目的：** 驗證共用初始帳密只用於首次登入，User 設定自己的密碼後可使用新密碼。
- **測試類型：** Integration / E2E
- **前置條件：** User A 尚未完成首次密碼設定；QA API 可用。
- **測試帳號及資料：** User A；依現行密碼政策建立的新 QA 密碼。
- **操作步驟：** 使用初始帳密登入；設定符合政策的新密碼；登出後以新密碼登入，再嘗試舊初始密碼。
- **預期結果：** 新密碼登入成功；舊初始密碼失效；帳號角色與授權不變。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需 QA DB/API 與帳號資料。

#### SELF-003 — 一般 User 修改自己的顯示名稱
- **測試目的：** 確認一般 User 可修改個人顯示名稱，且 Flutter 畫面與 API 結果一致。
- **測試類型：** Manual / E2E
- **前置條件：** Flutter Web 可執行；User A 已登入。
- **測試帳號及資料：** User A；新的 QA 顯示名稱。
- **操作步驟：** 從個人資料介面修改顯示名稱；重新載入頁面並查詢個人資料。
- **預期結果：** 顯示名稱更新並持久化；Email、User ID、角色、Token 與 Truck 授權不變。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — Flutter/Dart SDK 不可用，且需 QA API。

#### SELF-004 — 個人資料 API 不允許越權修改欄位
- **測試目的：** 確認 `/api/profile` 僅接受本人可修改的顯示名稱。
- **測試類型：** Integration / Security
- **前置條件：** 有 User A Token 與可用 QA API。
- **測試帳號及資料：** User A；包含 `email`、`account_role`、`status` 或 Truck 授權欄位的惡意/越權請求。
- **操作步驟：** 以 User A 呼叫 `PATCH /api/profile`，分別提交允許的顯示名稱及越權欄位；再查詢帳號與授權。
- **預期結果：** 只更新顯示名稱；越權欄位遭拒或忽略，且不得改變 Email、角色、狀態、Token 或授權。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需隔離 QA API/DB。

### D. Gmail OTP 密碼變更與忘記密碼

#### OTP-001 — 已登入 User 以 OTP 變更密碼
- **測試目的：** 驗證密碼變更用途的 OTP 寄送、驗證與密碼更新流程。
- **測試類型：** Integration / E2E
- **前置條件：** `MIGRATION_TEST_DATABASE_URL` 對應隔離測試 DB；部署已設定可用 SMTP noreply 寄件人及 OTP 簽章設定。
- **測試帳號及資料：** User A 的 QA Email；可收信的測試 Gmail。
- **操作步驟：** 已登入後要求密碼變更 OTP；收信並提交正確 OTP 與新密碼；登出後重新登入。
- **預期結果：** OTP 寄至 User Email；新密碼生效；舊 API Token/session 按密碼變更規則失效。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — DB 測試 URL 與 SMTP 部署設定目前未提供。

#### OTP-002 — 忘記密碼流程不要求先登入
- **測試目的：** 驗證既有忘記密碼用途可獨立完成，且不新增公開註冊。
- **測試類型：** Integration / E2E
- **前置條件：** 隔離 QA DB、可用 noreply SMTP 與測試 Email。
- **測試帳號及資料：** User B；收信可用的 QA Email。
- **操作步驟：** 登出狀態要求忘記密碼 OTP；以正確用途提交 OTP 和新密碼；使用新密碼登入。
- **預期結果：** OTP 只用於忘記密碼；更新成功後舊 Token 失效；沒有建立新帳號。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — DB 與部署 SMTP 設定目前未提供。

#### OTP-003 — OTP 格式、期限、失敗上限、雜湊與一次性使用
- **測試目的：** 逐一驗證六位數、五分鐘有效、最多五次錯誤、不可明文儲存、成功後一次性使用。
- **測試類型：** Automated / Integration
- **前置條件：** PostgreSQL OTP 整合測試環境已設定；不使用正式 DB。
- **測試帳號及資料：** 隔離測試 User；OTP 僅由受控測試郵件接收，不寫入日誌。
- **操作步驟：** 依序測試格式、過期、錯誤五次、資料庫 verifier、正確驗證後重複提交。
- **預期結果：** 不符合規則的 OTP 遭拒；DB 不保存明文；第五次錯誤後需重新取得；成功後不可重用。
- **實際結果：** 尚未執行本次 DB 整合驗收；Repository 有單元與需 DB 的整合測試。
- **狀態：** Blocked — `MIGRATION_TEST_DATABASE_URL` 未設定。

#### OTP-004 — Email 冷卻與每小時寄送限制
- **測試目的：** 驗證每 Email 60 秒冷卻及每小時最多五次，並確認拒絕時不替換有效 OTP。
- **測試類型：** Integration
- **前置條件：** 隔離 PostgreSQL OTP 測試環境及可控制時間／測試寄件器。
- **測試帳號及資料：** 同一 QA Email；測試用 OTP mailer。
- **操作步驟：** 60 秒內再次申請；跨過冷卻後累計一小時五次，再送第六次。
- **預期結果：** 冷卻內及第六次遭限流；計數以 Email 正規化後計算；拒絕不產生可用的新 OTP。
- **實際結果：** 尚未執行本次 DB 整合驗收。
- **狀態：** Blocked — `MIGRATION_TEST_DATABASE_URL` 未設定。

#### OTP-005 — IP 限速跨 Email 累計並只信任可信代理
- **測試目的：** 驗證同一 IP 十分鐘最多五次，跨 Email 累計，且 IP 來源不受偽造 Header 控制。
- **測試類型：** Automated / Integration / Security
- **前置條件：** 隔離 PostgreSQL；測試部署明確配置可信 Nginx CIDR 或不配置代理；不可直接暴露正式服務。
- **測試帳號及資料：** 多個 QA Email；可信代理與非可信來源的測試請求。
- **操作步驟：** 同一 IP 換不同 Email 觸發寄送；分別由可信與非可信 peer 提供 `X-Real-IP`；提交偽造 `X-Forwarded-For`。
- **預期結果：** 同 IP 第六次在十分鐘內遭拒且跨 Email 計數；可信代理僅採 `X-Real-IP`；未信任代理時使用 `RemoteAddr`，不直接信任 XFF。
- **實際結果：** 尚未執行本次完整限流整合測試；Repository 有 Client IP resolver 單元測試及需 PostgreSQL 的 OTP 限流測試。
- **狀態：** Blocked — DB 測試 URL／受控代理環境未設定。

#### OTP-006 — 不同用途隔離及重新寄送使同用途舊 OTP 失效
- **測試目的：** 確認 `password_change` 與 `forgot_password` 不互通，同用途新碼只撤銷同用途舊碼。
- **測試類型：** Integration
- **前置條件：** 隔離 PostgreSQL 與可收取測試郵件的 SMTP。
- **測試帳號及資料：** User A；兩種 OTP 用途各一組。
- **操作步驟：** 先取得密碼變更碼，再取得同用途新碼；另取得忘記密碼碼；逐一交叉提交。
- **預期結果：** 舊密碼變更碼失效；新密碼變更碼只用於該用途；忘記密碼碼只用於忘記密碼。
- **實際結果：** 尚未執行本次 DB 整合驗收。
- **狀態：** Blocked — DB 測試 URL 與郵件收取環境未提供。

#### OTP-007 — noreply SMTP 部署寄件與秘密管理
- **測試目的：** 確認 Go Backend 使用已授權 noreply 地址自動寄件，User Email 作收件地址，憑證不入版控。
- **測試類型：** Integration / Security
- **前置條件：** 已授權 SMTP 帳號或別名；安全配置 `SMTP_HOST`、`SMTP_PORT`、`SMTP_USERNAME`、`SMTP_PASSWORD`、`SMTP_FROM_EMAIL`、`SMTP_FROM_NAME`。
- **測試帳號及資料：** User A 的測試收件箱；只在受保護部署環境提供 SMTP 秘密。
- **操作步驟：** 發出測試 OTP；檢查郵件 From/To；檢查 Repository 及部署輸出不包含密碼或明文 OTP。
- **預期結果：** 郵件由授權 noreply 寄件地址送到 User Email；任何 SMTP 認證資訊均不在版控或日誌。
- **實際結果：** 尚未執行部署 SMTP 驗收；目前 SMTP 環境變數未設定。
- **狀態：** Blocked — 需部署 SMTP 授權與安全環境設定。

### E. Truck 建立、管理及八支 Camera

#### TRK-001 — 後端 UUID v4 產生器格式
- **測試目的：** 驗證系統識別碼使用 UUID v4，而非由管理者輸入或由流水號產生。
- **測試類型：** Automated
- **前置條件：** Go UUID 產生器單元測試可用。
- **測試帳號及資料：** 不需測試帳號；產生多個測試 UUID。
- **操作步驟：** 執行 UUID v4 產生器測試並檢查 UUID version/variant 位元。
- **預期結果：** ID 符合 UUID v4；此單元測試不替代完整 Truck API 建立驗收。
- **實際結果：** `go test -count=1 ./...` 通過；`controllers/account_controller_test.go` 的 `TestNewUUIDv4UsesRandomUUIDVersion` 通過。此結果只驗證 UUID 產生器，不代表 Truck 建立 API E2E 通過。
- **狀態：** Pass（UUID 產生器單元測試）。
- **執行準備：** 可本機執行 Go 單元測試。

#### TRK-002 — Super User 建立 Truck 不輸入 ID、車牌、名稱或顯示序號
- **測試目的：** 確認建立流程與現行決策一致，不要求管理者提供車輛識別欄位，且拒絕客戶端指定 `displayId`。
- **測試類型：** Manual / Integration
- **前置條件：** `/admin` 與管理 API 可用。
- **測試帳號及資料：** Super User；新 Truck。
- **操作步驟：** 在 Truck 管理頁建立 Truck；檢查送出的 API body、回應及建立後畫面；另測試於建立或狀態更新請求帶入 `displayId`。
- **預期結果：** 管理者不需輸入 Truck ID、車牌、自訂名稱或顯示序號；由後端產生 UUID `truckId`、資料庫 Sequence 分配整數 `displayId`；畫面以 `Truck-{displayId}` 顯示。新 Truck 的舊 `plateNo` 相容欄位為空字串；前端指定或變更 `displayId` 遭拒絕。
- **實際結果：** 尚未執行完整 Flutter Web + QA API E2E（後端控制器與 Flutter Widget 測試已有獨立覆蓋）。
- **狀態：** Blocked — 需 Flutter Web 與隔離 API/DB E2E。

#### TRK-003 — Truck 建立時自動配置八支 Camera
- **測試目的：** 確認每台新 Truck 固定擁有八支 Camera。
- **測試類型：** Integration
- **前置條件：** Truck A/B 可由 Super User 建立；隔離 DB/API 可用。
- **測試帳號及資料：** Super User、Truck A、Truck B。
- **操作步驟：** 建立兩台 Truck；呼叫 `GET /api/trucks/{truckID}/cameras` 或管理資料查詢；比對 Camera ID。
- **預期結果：** 每台各有 `cam01` 至 `cam08`，沒有缺漏、重複或需手動新增的 Camera。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需隔離 PostgreSQL/API。

#### TRK-004 — Truck 清單欄位、顯示序號、線上狀態與管理啟用狀態
- **測試目的：** 確認 UUID `truckId` 內部識別、整數 `displayId` 顯示、`online/offline` 與 `is_enabled` 分離，且舊 plate 欄位相容。
- **測試類型：** Integration / Manual
- **前置條件：** 至少一台 Truck online、一台 offline，且有啟用與停用狀態樣本。
- **測試帳號及資料：** Super User、Truck A/B。
- **操作步驟：** 查詢 `/api/admin/trucks`、`/api/trucks` 與管理／監控介面；比較 `truckId`、`displayId`、`plateNo`、`status`、`isEnabled`；讓設備狀態由測試 Publisher 改變。
- **預期結果：** API 同時回傳 UUID `truckId` 與整數 `displayId`；所有車機畫面以 `Truck-{displayId}` 顯示，`plateNo` 僅相容且新資料為空、不顯示車牌；設備狀態由系統更新、管理者不可手改；管理狀態獨立。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需隔離 API、資料與測試 Publisher。

### F. User-Truck 多對多授權

#### ACL-001 — 一位 User 可獲多台 Truck 授權
- **測試目的：** 驗證 User A 可被授權 Truck A 與 Truck B。
- **測試類型：** Integration / E2E
- **前置條件：** User A、Truck A/B 均啟用。
- **測試帳號及資料：** Super User、User A；Truck A/B。
- **操作步驟：** Super User 以 `PUT /api/admin/users/{userID}/trucks/{truckID}` 授予兩台 Truck；以 User A 查詢 `GET /api/trucks`。
- **預期結果：** 兩次授權成功；User A 只能看到兩台已授權且啟用的 Truck。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需隔離 DB/API 與登入測試資料。

#### ACL-002 — 查詢 User 與 Truck 既有授權關係
- **測試目的：** 驗證管理者可查詢 User→Truck 及 Truck→User 關係。
- **測試類型：** Integration / Manual
- **前置條件：** 有已建立的測試授權關係。
- **測試帳號及資料：** Super User；A–Truck A/B、B–Truck A。
- **操作步驟：** 從管理介面或 API 分別查詢 User 已授權 Truck 清單與 Truck 已授權 User 清單。
- **預期結果：** 回傳現存關係，且只供 Super User 查詢。
- **實際結果：** 隔離 QA API 的 Super User 呼叫 `GET /api/admin/user-truck-authorizations` 得到 3 筆既有關係；一般 User 呼叫同一路徑得到 403。以 Flutter Web 登入 Super User 後，授權頁同時顯示 User→Truck 與 Truck→User 清單。另透過 UI 解除 User A–Truck A 後，User B–Truck A 保留；測試結束後已在隔離 QA DB 還原 User A–Truck A。
- **狀態：** Pass（隔離 QA API／Flutter Web；未代表正式環境驗收）。

#### ACL-003 — 同一 Truck 可授權多位 User，解除 A 不影響 B
- **測試目的：** 驗證 Truck A 同時授權 A/B，移除 A–Truck A 不會移除 B 的權限。
- **測試類型：** Integration / Security
- **前置條件：** A–Truck A 與 B–Truck A 均已成功授權。
- **測試帳號及資料：** Super User、User A、User B；Truck A。
- **操作步驟：** 確認 A/B 均可查詢或觀看 Truck A；DELETE A–Truck A；重新檢查兩位 User 的 API/GPS/影像權限。
- **預期結果：** A 的新請求與新觀看 Token 遭拒；B 保持可用；不得 Kick/撤銷 B 的連線或授權。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需隔離 DB/API；既有即時連線撤銷另依 WHEP/GPS/錄影測試驗收。

#### ACL-004 — 一般 User 不可新增或解除授權
- **測試目的：** 驗證授權變更端點由後端 Super User 角色保護。
- **測試類型：** Automated / Security
- **前置條件：** Go 角色中介層單元測試可用。
- **測試帳號及資料：** User A Token；測試 User/Truck IDs。
- **操作步驟：** 執行角色中介層測試；於 QA API 再以 User A Token 呼叫授權 PUT 與 DELETE。
- **預期結果：** 一般 User 的授權變更請求遭拒且資料關係不變。
- **實際結果：** `go test -count=1 ./...` 通過；`services/auth_service_test.go` 的 SuperUser middleware 拒絕一般 User 測試通過。未對執行中的授權 PUT/DELETE API 做 HTTP E2E 呼叫。
- **狀態：** Pass（角色中介層單元測試；不代表授權 API E2E 已通過）。
- **執行準備：** 中介層測試可本機執行；路由整合需 QA API。

### G. 即時影像與 WHEP

#### LIVE-001 — Stream Token 綁定身分、Truck、版本與期限
- **測試目的：** 確認直播 Token 包含必要 claims，舊格式、錯誤簽章或過期 Token 遭拒。
- **測試類型：** Automated
- **前置條件：** Stream service 單元測試可用。
- **測試帳號及資料：** 測試 claims：User ID、Truck ID、雙方 `auth_version`、期限。
- **操作步驟：** 執行簽發／驗證測試；改變身份、版本、簽章與到期時間再驗證。
- **預期結果：** 只接受有效且完整綁定的 Token；Token 不被當成使用者登入 Token。
- **實際結果：** `go test -count=1 ./...` 通過；`tests/services/stream_service_test.go` 的 Token 驗證、過期 Token 與拒絕舊格式 Token 測試通過。
- **狀態：** Pass（Stream Token 單元測試）。
- **執行準備：** 可本機執行 Go 單元測試。

#### LIVE-002 — MediaMTX Callback 驗證 Basic 身分與目前授權
- **測試目的：** 確認 Basic username 必須等於簽章 Token User ID，且後端重新查核帳號、Truck、角色、授權及版本。
- **測試類型：** Automated / Integration
- **前置條件：** Go MediaMTX Callback 測試可用。
- **測試帳號及資料：** User A、User B、未授權 User C；Truck A/B。
- **操作步驟：** 執行 Callback 測試；涵蓋 User A Token 配 User C username、Bearer/無效 Token、停用狀態、版本落後、撤銷授權及 Super User。
- **預期結果：** 身分不符或權限失效回拒絕；不能只因 username 正確而放行。
- **實際結果：** `go test -count=1 ./...` 通過；`controllers/mediamtx_controller_test.go` 的 Basic username/簽章 Token 身分綁定、目前權限/版本及停用 Truck 測試通過。未在本次連接 MediaMTX 服務。
- **狀態：** Pass（Callback Controller 單元／SQL mock 測試；不代表 MediaMTX E2E 已通過）。
- **執行準備：** Callback 單元測試可本機執行；不代表指定 MediaMTX runtime E2E 通過。

#### LIVE-003 — 已授權使用者實際建立及結束 WHEP 播放
- **測試目的：** 驗證實際 Flutter Client、Backend 與 MediaMTX 的 Basic Auth 直播流程。
- **測試類型：** Integration / E2E
- **前置條件：** 指定 MediaMTX build、測試 Publisher、Flutter Web/mobile 測試環境及有效測試帳號可用。
- **測試帳號及資料：** User A、User B；Truck A `cam01`；合成影像。
- **操作步驟：** A/B 分別播放；檢查 Session List 的 user；切換 Camera、正常停止及重連；確認 Authorization/Token 未寫入日誌。
- **預期結果：** 播放成功、Session 身分正確、停止只結束自身播放器連線、重連取得適當 Token。
- **實際結果：** 尚未完成 Flutter Web/mobile 驗收。
- **狀態：** Blocked — Flutter SDK 不可用；需隔離 MediaMTX 與 Publisher。

#### LIVE-004 — Session List ID 精準 Kick 隔離其他 User/Camera
- **測試目的：** 驗證管理端能以 Session List 真實 ID 精準中斷 A，而 B 及 A 的其他 Camera 不受影響。
- **測試類型：** PoC / Integration
- **前置條件：** Task 1.1 安全 Callback Gate 通過；指定 MediaMTX build、合成 Publisher、WHEP 測試 Client 可用。
- **測試帳號及資料：** A 看 Truck A cam01/cam02；B 同看 cam01。
- **操作步驟：** 建立三個 Session；由 Session List 讀取 ID/user/path；使用官方 Session Kick API 只 Kick A 的 cam01 Session；檢查剩餘 Session、ICE/RTP。
- **預期結果：** A cam01 中斷；B cam01 與 A cam02 仍連線且 RTP 增加；不得使用 Path Kick 或將 WHEP DELETE 冒充管理 Kick。
- **實際結果：** 尚未完成 Task 1.1 精準 Kick Gate。
- **狀態：** Blocked — OpenSpec 1.1 未完成；不得用先前 Session DELETE 局部結果替代。

### H. GPS 即時、歷史與 WebSocket

#### GPS-001 — GPS 即時位置 API 權限
- **測試目的：** 驗證一般 User 只能讀取獲授權啟用 Truck 的即時位置，Super User 可讀取所有啟用 Truck。
- **測試類型：** Automated / Integration
- **前置條件：** Go Location Controller 測試可用；QA E2E 另需授權資料。
- **測試帳號及資料：** User A/B、Super User；Truck A/B 即時位置。
- **操作步驟：** 執行 Controller/authorization 測試；QA 時呼叫 `GET /api/trucks/{truckID}/location` 比較有權與無權情境。
- **預期結果：** 有權請求取得位置；未授權或停用 Truck 遭拒。
- **實際結果：** `go test -count=1 ./...` 通過；`controllers/location_controller_test.go` 的即時位置身份驗證、未授權 Truck 拒絕測試通過。未連接 QA DB/API 做端到端驗收。
- **狀態：** Pass（Controller 單元／SQL mock 測試）。
- **執行準備：** Go 模擬測試可本機執行；E2E 需 QA DB/API。

#### GPS-002 — GPS 歷史查詢與停用後資料保留
- **測試目的：** 確認既有歷史 API 存在、授權／Truck 狀態受檢查，且停用不刪歷史資料。
- **測試類型：** Integration / E2E
- **前置條件：** Truck A 有合成歷史座標；隔離 DB/API 可用。
- **測試帳號及資料：** Super User、User A、User B；Truck A 歷史位置。
- **操作步驟：** 呼叫 `GET /api/trucks/{truckID}/locations/history`；試不同授權角色；停用 Truck 再查；重新啟用後查詢。
- **預期結果：** 無權及停用期間請求遭拒；歷史列保留；重新啟用後依原授權可查詢；不重複開發既有 API。
- **實際結果：** 尚未執行本次端到端驗收；路由與 `LocationController.History()` 存在。
- **狀態：** Blocked — 需隔離 DB/API 與歷史資料。

#### GPS-003 — WebSocket 撤銷只關閉失去權限的 User
- **測試目的：** 驗證停用 User、Truck 或解除 A 授權時，只關閉 A 對該 Truck 的 Socket。
- **測試類型：** Automated / Integration
- **前置條件：** Location WebSocket loopback 測試可用；端到端需 A/B 同時連線。
- **測試帳號及資料：** A、B 同時訂閱 Truck A；A 另訂閱 Truck B。
- **操作步驟：** 執行 WebSocket 測試；依序撤銷 A 對 Truck A 的存取，觀察 A Truck A、B Truck A 與 A Truck B 的連線及位置更新。
- **預期結果：** 只關閉 A–Truck A；B 和 A–Truck B 繼續收到資料。
- **實際結果：** `go test -count=1 ./...` 通過；`controllers/location_controller_test.go` 的 `TestLocationControllerStreamRevokesOnlyUserWithoutTruckAccess` 雙使用者 loopback 測試通過，驗證只撤銷失去 Truck 存取權的連線。
- **狀態：** Pass（Go loopback WebSocket 測試；非部署環境 E2E）。
- **執行準備：** 可本機執行 Go loopback 測試；尚未執行本次驗收。

#### GPS-004 — GPS 車端資料寫入與既有監控回歸
- **測試目的：** 確認受管理 Truck 的合成位置仍可由既有資料入口寫入與更新。
- **測試類型：** Integration / E2E
- **前置條件：** 隔離 GPS Publisher/DB/API 可用。
- **測試帳號及資料：** Truck A/B；具時間戳、座標及精度的合成 GPS payload。
- **操作步驟：** 提交有效位置，再提交無效座標或越權 Truck 請求；檢查即時狀態與歷史資料。
- **預期結果：** 有效資料照既有規則更新；無效或不合法寫入遭拒；本次管理功能不改變原 GPS 格式與流程。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需隔離 DB/API 與合成來源。

### I. 錄影與下載

#### REC-001 — 錄影清單與播放 Token 受 Truck/Camera/時間範圍限制
- **測試目的：** 驗證錄影查詢及播放簽發流程只供目前有權使用者存取。
- **測試類型：** Integration / E2E
- **前置條件：** 隔離 MediaMTX 有合成錄影且 API/DB 可用。
- **測試帳號及資料：** A、B、Super User；Truck A `cam01` 測試錄影。
- **操作步驟：** 呼叫錄影清單與播放端點；篡改 Truck、Camera、時間範圍或角色後重試。
- **預期結果：** 合法範圍可取得清單/播放資料；錯誤身份或越權範圍遭拒；Token 綁定 User、Truck、版本及錄影範圍。
- **實際結果：** 尚未執行本次 E2E。
- **狀態：** Blocked — 需 MediaMTX、測試錄影及隔離 API/DB。

#### REC-002 — 錄影 Content 的完整及 Range Response 權限驗證
- **測試目的：** 確認有效 Token 可讀完整檔案／Range，失效版本或失去授權的請求遭拒。
- **測試類型：** Automated
- **前置條件：** Go Recording Controller 的 HTTP/Range 單元測試可用。
- **測試帳號及資料：** 測試 Token；完整檔與 `Range: bytes=...` 請求。
- **操作步驟：** 執行 Content 測試，覆蓋 200 完整檔、206 部分檔、無效/過期 Token、Truck/Camera/時間範圍不符、舊版本與解除授權。
- **預期結果：** 每個新 Content/Range 請求重新驗證權限；合法 Range 回 206，不合法請求遭拒。
- **實際結果：** `go test -count=1 ./...` 通過；Recording Controller 測試中的完整檔 200、Range 206、停用/版本失效及撤銷授權拒絕情境通過。未測試進行中的 Response 撤銷（另見 REC-004）。
- **狀態：** Pass（新請求與 Range Controller 單元測試；不代表中途撤銷已完成）。
- **執行準備：** Go 測試使用測試替身，不需正式資料庫或真實錄影。

#### REC-003 — User 下載授權範圍與歷史錄影保留
- **測試目的：** 驗證一般 User 僅能下載授權 Truck 錄影，管理停用不刪錄影。
- **測試類型：** Integration / E2E
- **前置條件：** Truck A 有合成錄影；A/B 授權矩陣建立。
- **測試帳號及資料：** A、B、Super User；Truck A/B 測試錄影。
- **操作步驟：** A 下載 A/B 錄影，B 嘗試下載未授權 Truck B；停用 Truck A 再請求；重新啟用後重試。
- **預期結果：** 未授權或停用時遭拒；停用不刪檔案或歷史資料；重新啟用後依現行權限可取得新 Token/新請求。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需真實隔離錄影來源及 API/DB。

#### REC-004 — 進行中的下載於撤銷後停止後續輸出且不影響他人
- **測試目的：** 驗證可追蹤並只取消指定 User 的慢速 Response，包含多 Range 與共用 Cache Fetch。
- **測試類型：** PoC / Integration
- **前置條件：** Recording Response Registry/撤銷設計及正式 Content/Range 測試環境可用；A/B 共享合成錄影來源。
- **測試帳號及資料：** A、B；A 多個慢速 Range；B 同時下載；A 對另一 Truck 的下載。
- **操作步驟：** 註冊多個 Response 並慢速傳輸；停用 A 或解除 A 授權；量測 DB 停用交易提交至 A 最後輸出時間；觀察 B、A 另一 Truck 與共用背景 Fetch。
- **預期結果：** 五秒內停止後續資料輸出是初始測試目標；已傳出資料不宣稱可撤回；只取消符合條件的 A Response，不取消 B 或共用 Fetch。
- **實際結果：** 尚未完成正式 Content/Range 與登記競態驗收；原型數據不可代替正式驗收。
- **狀態：** Blocked — OpenSpec Tasks 1.2/1.7/6.3 未完成。

### J. User／Truck 停用、重新啟用與權限撤銷

#### REV-001 — User 停用撤銷 API Token 且狀態轉換冪等
- **測試目的：** 確認停用 User 不可登入或使用受保護 API，API Token/OTP 被撤銷，重複操作不重複增加版本。
- **測試類型：** Automated / Integration
- **前置條件：** DB transaction 單元測試可用；E2E 需隔離 PostgreSQL。
- **測試帳號及資料：** User A；至少一筆 API Token 及 OTP 測試紀錄。
- **操作步驟：** 執行狀態交易測試；QA 時停用 A，重複停用並以原 API Token 呼叫 API/登入。
- **預期結果：** 停用狀態持續；Token/OTP 清除；狀態第一次轉換只增加一次 `auth_version`；登入與 API 使用遭拒。
- **實際結果：** `go test -count=1 ./...` 通過；`TestSetGeneralUserEnabled_DisableRevokesAPITokensInTransaction` SQL mock 驗證停用交易刪除 API Token/OTP；重新啟用 SQL mock 亦通過。但重複停用的 auth_version 冪等性及登入/API 全流程未由此 mock 測試完整證明；PostgreSQL 整合測試因 `MIGRATION_TEST_DATABASE_URL` 未設定而跳過。
- **狀態：** Blocked — SQL mock 子項通過，但完整案例仍待隔離 PostgreSQL 整合驗證。
- **執行準備：** mock 單元測試可本機執行；整合驗收需 DB URL。

#### REV-002 — User 重新啟用保留授權但不恢復舊 Token
- **測試目的：** 確認重新啟用不會讓停用前 API、直播或錄影 Token 再次有效。
- **測試類型：** Integration / Security
- **前置條件：** A 有 Truck 授權且在停用前已取得 API/觀看 Token；隔離 DB/API 可用。
- **測試帳號及資料：** User A；停用前 API、Stream、Recording Token；A–Truck A/B 授權。
- **操作步驟：** 停用 A；以原 Token 請求；重新啟用 A；重用全部舊 Token；再登入並取得新 Token。
- **預期結果：** 舊 Token 永久失效；原 Truck 授權關係保留；重新登入後新 Token 依目前授權可用。
- **實際結果：** 尚未執行本次完整 PostgreSQL/MediaMTX 驗收。
- **狀態：** Blocked — `MIGRATION_TEST_DATABASE_URL` 未設定；完整觀看 Token 驗證亦需隔離服務。

#### REV-003 — Truck 停用封鎖所有角色的系統端存取
- **測試目的：** 驗證停用 Truck 後拒絕 publish、直播、錄影及 GPS 新存取，且不表示車端程序停止。
- **測試類型：** Automated / Integration
- **前置條件：** Go 權限/Callback/Recording 測試可用；E2E 需隔離服務。
- **測試帳號及資料：** Super User、A、B；Truck A 與有效 Token。
- **操作步驟：** 執行 disabled Truck 的 Callback/Recording/權限測試；確認 API/GPS 新請求被拒絕。
- **預期結果：** 所有角色不能存取停用 Truck；車端未被宣稱或命令停止；Truck、Camera、授權、錄影及 GPS 歷史資料保留。
- **實際結果：** `go test -count=1 ./...` 通過；Go 測試涵蓋 MediaMTX publish/read/playback Callback、Recording Content、GPS Current/History/WebSocket 對停用 Truck 的拒絕。未啟動車機或 MediaMTX 做部署 E2E，也未執行遠端停止命令。
- **狀態：** Pass（後端拒絕規則單元測試；不代表完整跨服務 E2E 已通過）。
- **執行準備：** 單元測試可本機執行；實際 publish/WebRTC/GPS/Recording E2E 需隔離環境。

#### REV-004 — Truck 重新啟用恢復原授權但舊觀看 Token 不復活
- **測試目的：** 驗證重新啟用允許車端依原有重連方式重新連線，使用者需取得新 Token，舊版本 Token 仍失效。
- **測試類型：** Integration / Security
- **前置條件：** Truck A 停用前有 A/B 授權及有效 Token；隔離 DB/API/MediaMTX 可用。
- **測試帳號及資料：** A、B、Super User；Truck A 停用前的授權、Stream/Recording Token。
- **操作步驟：** 停用 Truck A；驗證所有存取拒絕且歷史資料保留；重新啟用；測試舊 Token，再由合法 User 取得新 Token。
- **預期結果：** 授權關係保留；舊 Token 因版本不符仍遭拒；新 Token 在權限有效時可用；不發送遠端停止/重啟命令。
- **實際結果：** 尚未執行本次完整 DB/MediaMTX E2E。
- **狀態：** Blocked — 需隔離 DB/API/MediaMTX 與測試資料。

#### REV-005 — Super User SQL 停用與重新啟用安全性
- **測試目的：** 確認 Super User 的建立/狀態由 DBA SQL 管理；停用刪除 API Token 並遞增版本，重新啟用不恢復舊 Token。
- **測試類型：** Integration / Security
- **前置條件：** 僅在隔離 QA DB；DBA 可使用現有 create/disable/enable SQL 範本。
- **測試帳號及資料：** QA Super User；至少一筆其 API Token。
- **操作步驟：** DBA 依現有 SQL 範本停用；以舊 Token 登入/呼叫管理 API；再重新啟用並重試舊 Token。
- **預期結果：** 停用後登入與管理 API 遭拒；停用 transaction 刪除 API Token 並只在狀態轉換增加 `auth_version`；重新啟用不恢復舊 Token。
- **實際結果：** 尚未執行本次 SQL/PostgreSQL 整合驗收。
- **狀態：** Blocked — 需 DBA 在隔離 QA DB 依程序操作；本次禁止資料庫寫入。

### K. `/admin` 路由與管理安全性

#### WEB-001 — Go Backend `/admin` direct entry、refresh 與 API 隔離
- **測試目的：** 驗證 Go SPA 路由直接開啟/重新整理管理路徑，且不攔截 API。
- **測試類型：** Automated
- **前置條件：** Go route tests 可用，測試 Web FS 含 `index.html`。
- **測試帳號及資料：** 不需帳號；`/admin`、`/admin/`、`/api/unknown`。
- **操作步驟：** 執行 Routes 測試，確認 `/admin` 和 `/admin/` 回傳 Flutter index，未知 API 不回傳 SPA index。
- **預期結果：** 管理路徑可載入 App shell；`/api` 不被 SPA fallback 攔截；正式 Web build/deployment 的瀏覽器刷新仍須另驗。
- **實際結果：** `go test -count=1 ./...` 通過；`routes/routes_test.go` 的 `TestNew_AdminRoutesServeAppIndex` 與 `TestNew_UnknownAPIRouteDoesNotServeAppIndex` 通過。這驗證 Go SPA fallback，不代表 Flutter build/瀏覽器 refresh E2E 通過。
- **狀態：** Pass（Go Routes 單元測試）。
- **執行準備：** Go route tests 可本機執行。

#### WEB-002 — Flutter `/admin` 角色導覽及行動端限制
- **測試目的：** 確認 Super User 可在 Web 進管理介面、一般 User 看不到管理 UI，行動端不提供管理 UI。
- **測試類型：** Widget / E2E
- **前置條件：** Flutter/Dart SDK 及瀏覽器可用；Flutter app 已成功取得登入角色。
- **測試帳號及資料：** Super User、User A；Web 與行動平台。
- **操作步驟：** 執行 `admin_route_guard_test.dart`；Web 分別以兩種角色開啟 `/admin`；行動端檢查管理路徑。
- **預期結果：** Super User Web 顯示管理頁；一般 User 不顯示管理頁且收到無權限導覽；行動 App 不顯示管理介面。
- **實際結果：** 在暫存 Flutter 3.47.9 SDK／專案副本執行 Widget tests，角色導覽及未登入 `/admin` 測試通過；Chrome 實際開啟 `/admin`，Super User 管理介面可載入，一般 User 的管理路由防護由 Widget test 驗證。原本 `127.0.0.1:18081/admin` 直接進入及重新整理都沒有 404；未登入刷新後回到根路徑登入頁，尚未驗證登入後刷新是否保留 `/admin`。Android／iOS 行動端尚未驗收。
- **狀態：** Blocked — Web 部分已驗證；行動端仍未驗收。

#### WEB-003 — 未登入者與一般 User 直接呼叫管理 API
- **測試目的：** 驗證未登入及一般 User 都由 Go Backend 拒絕管理 API。
- **測試類型：** Automated / Security
- **前置條件：** Go Auth/Route 單元測試可用。
- **測試帳號及資料：** 無 Authorization、一般 User Token、Super User Token；管理 API 路由。
- **操作步驟：** 執行 role middleware/route tests；QA 時直接請求 User、Truck、授權管理端點。
- **預期結果：** 未登入拒絕；一般 User 因角色不足拒絕；Super User 在啟用狀態下通過後端檢查。
- **實際結果：** `go test -count=1 ./...` 通過；Route 測試驗證管理路由需登入，Auth middleware 測試驗證一般 User 不符合 Super User 角色。未對執行中的 Backend 直接呼叫所有管理端點。
- **狀態：** Pass（Go Route/Auth 單元測試；不代表實際 API E2E 已通過）。
- **執行準備：** Go 單元測試可本機執行；實際 API 需 QA 服務。

#### WEB-004 — 管理介面完整操作流程與授權清單
- **測試目的：** 驗證管理 UI 可串接 User/Truck/授權操作並正確顯示狀態。
- **測試類型：** Manual / E2E
- **前置條件：** Flutter Web 已建置；QA API 與帳號資料可用。
- **測試帳號及資料：** Super User、User A/B、Truck A/B。
- **操作步驟：** 建立及查詢 User/Truck、修改 Email、停用/啟用、授權/解除授權；嘗試檢視既有關係。
- **預期結果：** 現有管理操作依後端結果更新；授權新增/解除可操作，且列表及狀態反映後端資料。
- **實際結果：** 隔離 QA 瀏覽器顯示 User 清單、Truck 清單、每台 8 支 Camera 與雙向授權清單；Truck 停用／重新啟用後狀態更新。舊版 Flutter server 在解除授權後出現 `setState` Future 錯誤；已修正同步 state callback，最新來源的 Widget 測試覆蓋 Truck 狀態更新及解除授權。最新 UI 的解除操作在隔離 QA 中成功且未影響 User B。完整建立 User／Truck、修改 Email、授權新增流程及所有錯誤情境尚未完成瀏覽器端到端驗收；再授權時測試登入 Token 已逾期，遂以 QA DB 還原測試關係。
- **狀態：** Blocked — 部分管理流程已由實際 Web/API 驗證；完整 UI E2E 尚未完成。

### L. 原有監控功能回歸

#### REG-001 — 一般 User 原有登入與監控網站流程
- **測試目的：** 確認新增 `/admin` 後，根路徑、`/login`、個人資料及既有監控操作仍可用。
- **測試類型：** E2E
- **前置條件：** Flutter Web build、QA API、登入資料可用。
- **測試帳號及資料：** User A；至少一台已授權且啟用 Truck。
- **操作步驟：** 由根路徑開始登入，查看 Truck/Camera，往返個人資料和監控頁，重新整理頁面。
- **預期結果：** 原登入與監控流程保持；一般 User 不出現管理入口；路由刷新不破壞狀態。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — Flutter SDK 與 QA E2E 環境未備妥。

#### REG-002 — Flutter WHEP Camera 切換、斷線與重連
- **測試目的：** 回歸 Flutter Web 播放器使用 Basic Auth、正確 User/Token，切換與重連不串錯身份。
- **測試類型：** E2E / Integration
- **前置條件：** Flutter SDK、實際 Web app、MediaMTX、合成 Publisher 與瀏覽器可用。
- **測試帳號及資料：** User A；Truck A cam01/cam02。
- **操作步驟：** 播放 cam01、切到 cam02、斷線再重連；檢查 WHEP POST/DELETE、Session List user、CORS Preflight 與 RTP。
- **預期結果：** 每個 Session 使用當前 User ID 及有效 Stream Token；舊 Session 結束；重新播放成功；不記錄 Authorization/Token。
- **實際結果：** 尚未執行 Flutter 實際驗收；既有自製測試頁結果不能替代本案例。
- **狀態：** Blocked — Flutter/Dart SDK 不可用，且需 MediaMTX/Publihser E2E 環境。

#### REG-003 — 原有 GPS 畫面即時及歷史資料
- **測試目的：** 確認授權 User 原有 GPS 即時/歷史監控在新角色規則下可用。
- **測試類型：** E2E
- **前置條件：** Flutter Web/mobile、QA API/DB 與合成 GPS 資料可用。
- **測試帳號及資料：** User A、Truck A/B；即時與歷史測試位置。
- **操作步驟：** 開啟即時位置及歷史頁；比對 API 結果；切換到未授權 Truck。
- **預期結果：** 授權 Truck 正常顯示；未授權/停用 Truck 遭拒；歷史查詢保留原日期與資料行為。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需 Flutter、QA API/DB 與測試資料。

#### REG-004 — 原有錄影搜尋、播放與下載
- **測試目的：** 確認錄影清單、播放與下載在新 Token 權限檢查下保持相容。
- **測試類型：** E2E / Integration
- **前置條件：** Flutter Web/mobile、MediaMTX、隔離測試錄影與 API 可用。
- **測試帳號及資料：** User A、Truck A cam01；合成錄影及可用 Range。
- **操作步驟：** 搜尋錄影、播放、下載完整檔及 Range；以 User B 試未授權內容。
- **預期結果：** 已授權內容照既有流程播放/下載；未授權內容拒絕；測試不替代中途撤銷 PoC。
- **實際結果：** 尚未執行。
- **狀態：** Blocked — 需 Flutter、MediaMTX 與測試錄影。

#### REG-005 — 行動 App 保留監控功能且無管理介面
- **測試目的：** 確認行動版保留原監控工作流程，不新增 `/admin` 管理功能。
- **測試類型：** E2E / Manual
- **前置條件：** Flutter/Dart SDK、Android SDK/JDK 及 Emulator 或實體裝置可用；QA API/MediaMTX 可用。
- **測試帳號及資料：** User A；Truck A 合成影像/GPS/錄影。
- **操作步驟：** 執行 Flutter tests/build；在裝置登入並測試即時影像、GPS、錄影；以管理角色登入時確認行動端不顯示管理介面。
- **預期結果：** 行動版監控功能正常；管理介面僅 Web 提供。
- **實際結果：** 尚未執行；目前 `flutter`、`dart`、`adb`、`java` 不在 PATH，Android SDK 環境變數未設定。
- **狀態：** Blocked — Flutter/Dart 與 Android 建置環境不可用。

## 執行可行性盤點

以下依上述 54 個 Test Case 計算；分類可重疊，因為有些案例同時需要 Flutter、QA API 與 MediaMTX。`Not Run` 不代表通過。

| 分類 | 數量 | 案例／現況 |
| --- | ---: | --- |
| 可立即執行既有 Go 單元／SQL mock 測試 | 15 | AUTH-002、AUTH-003、AUTH-005、SELF-001、TRK-001、ACL-004、LIVE-001、LIVE-002、GPS-001、GPS-003、REC-002、REV-001、REV-003、WEB-001、WEB-003。這些僅驗證現有自動化覆蓋的單元行為，不能取代 E2E。 |
| 涉及 Flutter/Dart 的案例 | 17 | AUTH-001、USER-001–004、SELF-003、TRK-002、TRK-004、ACL-002、LIVE-003、WEB-002、WEB-004、REG-001–005。Flutter 3.47.9 暫存 SDK 已用於 40 個 Widget tests、Analyze 及 Web release build；表列案例仍有部分需要 QA API/DB、行動裝置或外部串流。 |
| 直接受缺少 API 阻擋 | 0 | User-Truck 關係清單 API 已補齊並由 ACL-002 驗證。WEB-004 目前剩下完整瀏覽器操作流程及其他整合驗收，不再受清單 API 缺失阻擋。 |
| 需要 Gmail/SMTP 部署設定 | 3 | OTP-001、OTP-002、OTP-007；本次 PowerShell 程序環境沒有 `SMTP_*` 或 OTP signing 環境變數；部署 secret 是否已配置需由部署管理者確認。 |
| 需要 PostgreSQL 整合環境 | 26 | AUTH-001/004、USER-001–003、SELF-002/004、OTP-001–006、TRK-002–004、ACL-001/003、GPS-002/004、REC-001/003、REV-002/004/005、REG-003。`MIGRATION_TEST_DATABASE_URL` 目前未設定；本次不設定也不執行 Migration。 |
| 依賴未完成的外部撤銷 PoC | 2 | LIVE-004（Task 1.1 安全 Callback 下 Session ID 精準 Kick Gate）、REC-004（正式 Recording Response/Range 中途撤銷、競態及五秒目標）。 |
| 需要隔離 MediaMTX、合成 Publisher 或測試錄影的整合驗收 | 7 | LIVE-003/004、REC-001/003/004、REG-002/004；PoC/測試必須使用隔離服務及合成資料。LIVE-004、REC-004 另外受未完成 PoC Gate 阻擋。 |

Go CLI 可用，`go test -count=1 ./...` 已通過。Flutter 3.47.9／Dart 3.13.7 暫存 SDK 位於 `%TEMP%`，未加入系統 PATH；套件解析與 Flutter 測試都在暫存專案副本執行，Repository 的 `pubspec.lock` 未更新。`adb`、`java` 不可用，`ANDROID_HOME` 與 `ANDROID_SDK_ROOT` 未設定，因此行動端建置及實機驗收仍受阻。

Repository 要求：`apps/mobile/pubspec.yaml` Dart SDK constraint 為 `^3.12.0`；`pubspec.lock` 記錄 Dart `>=3.12.0 <4.0.0`、Flutter `>=3.44.0`。CI 使用 Flutter stable `3.47.9`，建議驗收對齊該版本，不修改套件版本。

## Windows PowerShell Flutter 命令

本次用暫存 Flutter 3.47.9 SDK 及專案副本執行驗證，沒有修改系統 PATH 或 Repository 的套件版本。若要在 PowerShell 重跑，將 `<Flutter SDK 路徑>` 換成自己的 SDK 路徑；不需要修改 Execution Policy。

```powershell
# 將目前 PowerShell 工作階段的 Flutter SDK 加入 PATH（不改系統設定）
$env:Path = "<Flutter SDK 路徑>\bin;$env:Path"
flutter --version
dart --version
flutter doctor -v
flutter devices

Set-Location .\apps\mobile
flutter pub get
dart format --output=none --set-exit-if-changed lib test
flutter analyze --no-fatal-infos
flutter test --coverage
flutter build web --release
```

建議先完成 Analyze、Widget tests、Web build，再於隔離 QA 環境執行瀏覽器 E2E。Android Build/裝置驗收另需 Android SDK、`adb`、相容 JDK 與 Emulator/實體裝置；目前這些工具尚不可用。`flutter pub get` 需要依專案原 lockfile 取得套件；不得為了通過測試而執行會更新 lockfile 的套件升級。

## 建議測試順序

1. Go 單元與 SQL mock 測試已執行；需 PostgreSQL 的案例仍須提供隔離 DB 後再驗證。
2. 由 QA/DBA 準備隔離 DB 與三個專用帳號，再依序完成登入、管理 User、首次登入、Profile 與 User-Truck 矩陣；本次未建立資料或執行 SQL。
3. 在安全 SMTP 設定完成後驗證 OTP；先做格式/用途/Email 與 IP 限速，再做可收信的端到端密碼變更及忘記密碼。
4. 使用合成資料驗證 Truck/Camera、即時 GPS、歷史 GPS、錄影清單、下載與停用/重新啟用資料保留。
5. Flutter Widget tests、Analyze、Web release build 與部分 `/admin` 瀏覽器操作已完成；後續補齊完整 Web E2E，再準備 Android SDK/裝置完成行動端回歸。
6. 最後才執行 MediaMTX WHEP 精準 Kick 與 Recording Response 中途撤銷 PoC；兩者未通過前不得標記撤銷驗收完成或使用會中斷其他使用者的替代方式。
7. 全部案例使用實際結果更新本文件；OpenSpec Tasks 僅在對應驗收證據通過後更新。

## 本次執行紀錄

- Test Case 數量：54（Pass：15；Fail：0；Not Run：0；Blocked：39）。Pass 僅表示該案例對應的驗收範圍通過，不代表同領域所有 E2E 都已驗收。
- 本次選定執行的 15 個案例：14 項在 Go 單元／SQL mock 範圍通過；REV-001 的 SQL mock 子項通過，但完整 PostgreSQL transaction/integration 條件未驗證，故保留 Blocked。
- 本次選定 15 項中：Pass 14、Fail 0、Skipped 0、Blocked 1。
- `go test -count=1 ./...` 全套件通過；因 `MIGRATION_TEST_DATABASE_URL` 未設定，4 個 DB Migration 測試、1 個 Self-Service PostgreSQL 測試及 2 個 OTP PostgreSQL 測試依 `t.Skip` 條件跳過。這 7 項不屬於所選 15 個本機測試案例的已通過範圍。
- 首次執行因預設 Go build cache 回報 `Access is denied`，尚未進入測試；改用 `%TEMP%\rtvs-test-go-cache-20261209` 後同一命令成功。未修改 Repository 程式碼或設定。
- 資料庫帳號／資料建立：無。
- Migration、Seed、服務重啟：均未執行。
- OpenSpec Task：未修改。

### 2026-12-09 管理介面 QA 延續

- `go test -count=1 ./...` 全套件通過。
- Flutter 暫存 SDK：Flutter 3.47.9、Dart 3.13.7；在暫存專案副本執行 `flutter test --no-pub --reporter expanded`，40/40 通過。一次新增的解除授權 Widget test 初次因未捲動到按鈕而失敗；修正測試操作後通過，這不是產品功能失敗。
- `flutter analyze --no-pub` 通過，最終結果為 `No issues found`。修正了管理畫面的兩處 curly-braces info lint。Web release build 成功，輸出留在 `%TEMP%` 專案副本。
- 隔離 QA API：Super User 取得授權清單 3 筆；General User 對同一路徑取得 403。API 與 Chrome 僅連到本機 QA 服務，不連正式環境。
- Chrome `/admin`：Super User 進入管理介面；管理頁顯示 User、Truck、每台 8 支 Camera 與雙向授權。實際解除 User A–Truck A 後清單更新，User B–Truck A 保留；最終透過隔離 QA DB 還原 A–Truck A，並確認 User A 的兩筆、User B 的一筆授權及兩台 Truck 均啟用。
- 舊 Flutter server `127.0.0.1:18083` 仍載入舊程式，解除授權後重現 `setState` callback 回傳 Future 錯誤。新來源在 `127.0.0.1:18084` 驗證解除授權後沒有該錯誤；新增測試涵蓋解除授權與 Truck 狀態重載。
- Web 一般 User／未登入路由防護有 Widget 測試；行動端、完整建立/修改流程、Gmail SMTP、WHEP Session 精準 Kick、Recording Response 撤銷及正式服務環境仍未驗收。
- QA 測試 DB 資料僅建立於一次性隔離容器；本次沒有執行 Migration、Seed 或變更 OpenSpec Tasks。測試期間曾以 SQL 還原測試關係，最終資料已核對回原授權矩陣。
- Analyze 初次以嚴格預設值回報兩個 info lint；修正後以嚴格預設值重跑為 `No issues found`。本次只在暫存專案副本解析套件，沒有再修改 Repository 的 `pubspec.lock`。
