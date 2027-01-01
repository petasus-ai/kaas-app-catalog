# The catalog's glossary

The terms and sentences of the App Store's texts that the console's glossaries do not have. [The languages of the catalog](README.md) says when this one decides, and how to
add a row. `X`, `Y` and `N` stand for what changes.

## Terms

A note names the page a form was found on. `Composed` is for a form made from the glossaries' words, and `Review` for one that the native reviews of January 2027
settled without naming a page: when you find one that says otherwise, change the row and the texts together.

| English | ko | zh | tc | ja | Note |
|---|---|---|---|---|---|
| agent (a program of a language model that uses tools) | 에이전트 | 智能体 | 代理程式 | エージェント | Review. In zh, 代理 is a proxy or a program on a node |
| broker (Kafka) | 브로커 | 代理 | 代理程式 | ブローカー | The console's. Name Kafka beside it, as zh and tc use the word for an agent too |
| chat page | 채팅 화면 | 聊天页面 | 聊天頁面 | チャット画面 | The console's |
| cluster without Internet access | 인터넷에 연결되지 않은 클러스터 | 无法访问互联网的集群 | 沒有網際網路連線的叢集 | インターネットに接続できないクラスター | Review. In ja, サイト for "site" reads as a website |
| compute node, login node (Slurm) | 컴퓨트 노드, 로그인 노드 | 计算节点, 登录节点 | 運算節點, 登入節點 | 計算ノード, ログインノード | Review |
| custom resource definition (CRD) | CRD | CRD, 定制资源定义 | CRD, 自訂資源定義 | CRD, カスタムリソース定義, リソース種別 | The console's. CRD alone is right for these readers |
| dashboard (of a BI tool: Superset, Metabase, Redash) | 대시보드 | 仪表板 | 儀表板 | ダッシュボード | Review. In zh, the console's 监控面板 is for monitoring (Grafana, SigNoz, Ray) |
| dataset | 데이터 세트 | 数据集 | 資料集 | データセット | Review |
| experiment (machine learning) | 실험 | 实验 | 實驗 | 実験 | Review |
| feature store | 피처 스토어 | 特征存储 | 特徵存放區 | 特徴量ストア | Review |
| guardrail model | 가드레일 모델 | 护栏模型 | 用於防護機制的模型 | ガードレールモデル | Review. The rule itself is the console's term |
| mirror (of a package index) | 미러 | 镜像站 | 鏡像站 | ミラー | Review. Not 镜像 alone, which is an image |
| model provider (a company whose models are called) | 모델 제공자 | 模型提供商 | 模型提供者 | モデルプロバイダー | The console's "provider" with "model". In ko, 공급자 is only in ID 공급자, an identity provider |
| online values (of a feature store) | 온라인 값 | 在线特征值 | 線上特徵值 | オンラインの値 | Review |
| operator (a program that runs an application) | 오퍼레이터 | Operator | Operator | オペレーター | The console's |
| primary server (of a database) | 주 서버 | 主服务器 | 主要伺服器 | プライマリサーバー | The console's "primary" with "server" |
| project (of an app's own, as in Dependency-Track) | 프로젝트, with the app's name beside it | 项目, the same | 專案, the same | プロジェクト, the same | The word alone is the console's project |
| repair (Cassandra) | 리페어(repair) | 修复 | 修復 | 修復 | Review. In ko, 복구 reads as restoring a backup |
| replica set (MongoDB) | 복제본 세트 | 副本集 | 複本集 | レプリカセット | MongoDB's own pages. The console's glossary rules the ja form out, for the Kubernetes ReplicaSet: here it is MongoDB's and right |
| replication factor | 복제 계수 | 复制因子 | 複寫因數 | レプリケーション係数 | Review |
| served model, registered model | 서빙 중인 모델, 등록한 모델 | 已部署的模型, 已注册的模型 | 部署的模型服務, 註冊的模型 | 提供中のモデル, 登録済みのモデル | Never "model" alone where a text has both |
| server of your own (that the company runs) | 자체 서버 | 自有服务器 | 您自有的伺服器 | 自社のサーバー | Review. In ja, 独自の is "special"; it is right for your own image or application |
| shard (ClickHouse) | 샤드 | 分片 | 分片 | シャード | Review. In tc, the console's 碎片 is for OpenSearch |
| software bill of materials (SBOM) | 소프트웨어 자재 명세서 | 软件物料清单 | 軟體物料清單 | ソフトウェア部品表 | Review. SBOM follows in parentheses |
| to unseal (OpenBao) | 봉인 해제 | 解封 | 解除密封 | アンシール | Review |
| values (of an app) | 값 | 应用设置 | values | values | The console's for ko and zh |
| web UI | 웹 UI | Web 界面 | 網頁介面 | ウェブUI | Review |
| worker (Dynamo) | 워커 | worker | 工作單元 | ワーカー | Review. In tc, Trino's and Ray's are 工作節點 and Temporal's and Prefect's 工作者 |
| agent, proxy (of Zabbix) | 에이전트, 프록시 | Zabbix agent, Zabbix proxy | 代理程式, Proxy | エージェント, プロキシ | Review. In zh, both would be 代理 |

## Sentences

These come back in many texts. Use them word for word, with the names of the case, so that a reader knows each again.

### What an app leaves

| | |
|---|---|
| en | X are kept when the app is deleted. To use them again, reinstall the app with the same name in the same project. |
| ko | 앱을 삭제해도 X은(는) 남으므로, 같은 프로젝트에 같은 이름으로 다시 설치하면 그대로 이어서 사용할 수 있습니다. |
| zh | 删除应用后，X 会保留，在同一项目中以相同名称重新安装即可继续使用。 |
| tc | 刪除應用程式後，X 會保留，因此在同一專案中以相同名稱重新安裝時，會沿用這些資料。 |
| ja | アプリを削除しても、Xは残り、同じプロジェクトに同じ名前で再度インストールすると、そのまま引き継がれます。 |

### What a stack leaves

| | |
|---|---|
| en | When you delete the stack, X are kept in the project. If you reinstall the stack, it uses them again. |
| ko | 스택을 삭제해도 X은(는) 프로젝트에 남으며, 스택을 다시 설치하면 그대로 이어서 사용할 수 있습니다. |
| zh | 删除堆栈后，X 会保留在项目中，重新安装即可继续使用。 |
| tc | 刪除堆疊後，X 會保留在專案中，重新安裝時會沿用這些資料。 |
| ja | スタックを削除しても、Xはプロジェクトに残り、再度インストールすると、そのまま引き継がれます。 |

### Databases after a stack

| | |
|---|---|
| en | The databases keep running until you delete them. |
| ko | 데이터베이스는 스택을 삭제한 후에도 사용자가 직접 삭제할 때까지 계속 실행됩니다. |
| zh | 堆栈删除后，数据库仍会继续运行，直到手动将其删除。 |
| tc | 資料庫在刪除堆疊後仍會繼續執行，直到您將其刪除。 |
| ja | データベースは、スタックの削除後も、手動で削除するまで動作し続けます。 |

### One app in a cluster

| | |
|---|---|
| en | Install only one per cluster. |
| ko | 클러스터에 하나만 설치합니다. |
| zh | 每个集群只能安装一个。 |
| tc | 每個叢集僅限安裝一個。 |
| ja | クラスターごとに1つだけインストールします。 |

### One stack in a cluster

| | |
|---|---|
| en | Only one can be installed per cluster, in the project X. |
| ko | 클러스터에 하나만, X 프로젝트에 설치합니다. |
| zh | 每个集群只能安装一个，安装在项目 X 中。 |
| tc | 每個叢集僅限安裝一個，位於專案 X 中。 |
| ja | クラスターごとに1つだけ、プロジェクトXにインストールします。 |

### The app that has to be there first

| | |
|---|---|
| en | Install the app X first, because it runs the cluster. |
| ko | 이 클러스터를 운영하는 X 앱을 먼저 설치해야 합니다. |
| zh | 集群由应用 X 负责运行，请先安装该应用。 |
| tc | 它由應用程式 X 執行，因此必須先安裝該應用程式。 |
| ja | アプリXが管理するため、このオペレーターを先にインストールする必要があります。 |

### For the next task of a stack

| | |
|---|---|
| en | The ConfigMap &lt;release>-connection provides the connection details for the next task of a stack. |
| ko | 스택의 다음 작업에서 사용할 연결 정보는 &lt;release>-connection 컨피그맵에 있습니다. |
| zh | 配置字典 &lt;release>-connection 中存放连接信息，供堆栈的下一个任务使用。 |
| tc | 設定字典 &lt;release>-connection 存放連線資訊，供堆疊的下一個任務使用。 |
| ja | スタックの次のタスクで使用する接続情報は、ConfigMap &lt;release>-connectionにあります。 |

### A model app

The first sentence goes once the model has passed its test on a GPU. `internal/descriptions/model.go` has them.

| | |
|---|---|
| en | Not tested on a GPU yet: what it needs of one is an estimate. The app runs X with vLLM, and offers it to the cluster's model gateway. The model comes from Hugging Face, once, to a volume that stays when the app is deleted. |
| ko | 아직 GPU에서 테스트하지 않았으므로, 필요한 GPU 사양은 추정한 값입니다. 앱은 X 모델을 vLLM으로 실행하고, 클러스터의 모델 게이트웨이에서 사용할 수 있게 합니다. 모델은 Hugging Face에서 볼륨으로 한 번만 다운로드하며, 앱을 삭제해도 이 볼륨은 남습니다. |
| zh | 尚未在 GPU 上测试，因此所需的 GPU 规格为估算值。应用使用 vLLM 运行 X，并通过集群的模型网关提供该模型。模型只需从 Hugging Face 下载到卷中一次，删除应用后，该卷会保留。 |
| tc | 尚未在 GPU 上測試，因此所需的 GPU 規格為預估值。應用程式使用 vLLM 執行 X，並透過叢集的模型閘道提供該模型。模型只需從 Hugging Face 下載到磁碟區一次，刪除應用程式後，該磁碟區會保留。 |
| ja | GPUではまだテストしていないため、必要なGPUの仕様は推定値です。アプリはXをvLLMで実行し、クラスターのモデルゲートウェイで使用できるようにします。モデルはHugging Faceからボリュームに1回だけダウンロードされ、アプリを削除してもこのボリュームは残ります。 |

A model that runs without a GPU has one of these in place of "The app runs X with vLLM": the first a model for CPUs only, the second one that runs
on both.

| | |
|---|---|
| en | The app runs X with llama.cpp on CPUs only, and offers it to the cluster's model gateway. |
| ko | 앱은 GPU 없이 CPU에서 X 모델을 llama.cpp로 실행하고, 클러스터의 모델 게이트웨이에서 사용할 수 있게 합니다. |
| zh | 应用仅使用 CPU，通过 llama.cpp 运行 X，并通过集群的模型网关提供该模型。 |
| tc | 應用程式僅使用 CPU，透過 llama.cpp 執行 X，並透過叢集的模型閘道提供該模型。 |
| ja | アプリは、GPUを使わずCPUだけでXをllama.cppで実行し、クラスターのモデルゲートウェイで使用できるようにします。 |

| | |
|---|---|
| en | The app runs X with vLLM on a GPU, or with llama.cpp on CPUs only, and offers it to the cluster's model gateway. |
| ko | 앱은 X 모델을 GPU에서는 vLLM으로, CPU에서는 llama.cpp로 실행하고, 클러스터의 모델 게이트웨이에서 사용할 수 있게 합니다. |
| zh | 应用在 GPU 上使用 vLLM，或仅用 CPU 时使用 llama.cpp 运行 X，并通过集群的模型网关提供该模型。 |
| tc | 應用程式在 GPU 上使用 vLLM，或僅用 CPU 時使用 llama.cpp 執行 X，並透過叢集的模型閘道提供該模型。 |
| ja | アプリはXを、GPUではvLLMで、CPUだけの場合はllama.cppで実行し、クラスターのモデルゲートウェイで使用できるようにします。 |

### What a change of a parameter does

The `effect` of a parameter says in one line what its change does to a stack that runs. Give one only after the chart was rendered with both values and compared,
and never guess: a parameter without one is shown with its old and its new value alone. Each ends with its period, as the console puts one after the other.

| The chart | en | ko | zh | tc | ja |
|---|---|---|---|---|---|
| A Deployment that never has fewer pods | Replaces the replicas one at a time, without interruption. | 복제본을 하나씩 교체, 중단 없음. | 逐个更换副本，服务不中断。 | 逐一更換複本，服務不中斷。 | レプリカを1つずつ入れ替えます。サービスは中断しません。 |
| A single pod, stopped before the next one starts | Restarts the app. It cannot be used until it is ready again. | 앱 재시작, 준비될 때까지 사용 불가. | 重启应用，就绪前无法使用。 | 重新啟動應用程式，就緒前無法使用。 | アプリを再起動します。準備が完了するまで使用できません。 |
| Only the HTTPRoute | Changes only the public route, without a restart. | 공개 라우트 변경, 재시작 없음. | 仅更改公开路由，不会重启。 | 僅變更公開路由，不會重新啟動。 | 公開ルートのみを変更します。再起動はしません。 |
| Only the NetworkPolicy | Changes only the network policy, without a restart. | 네트워크 정책 변경, 재시작 없음. | 仅更改网络策略，不会重启。 | 僅變更網路原則，不會重新啟動。 | ネットワークポリシーのみを変更します。再起動はしません。 |
| Only the HorizontalPodAutoscaler | Changes the autoscaling range, without interruption. | 오토스케일링 범위 변경, 중단 없음. | 更改自动扩缩的范围，服务不中断。 | 變更自動調整的範圍，服務不中斷。 | オートスケーリングの範囲を変更します。サービスは中断しません。 |
| A volume whose size the chart keeps | Applies only to the first installation. Existing volumes do not change. | 처음 설치할 때만 적용, 기존 볼륨 유지. | 仅在首次安装时生效，现有的卷保持不变。 | 僅在首次安裝時套用，現有的磁碟區不會變更。 | 初回インストール時にのみ適用されます。既存のボリュームは変わりません。 |
| `instances` of CloudNativePG | Adds or removes replicas. The primary server keeps running. | 복제본 추가 또는 제거, 주 서버 유지. | 增加或减少副本，主服务器继续运行。 | 新增或移除複本，主要伺服器會繼續執行。 | レプリカを追加または削除します。プライマリサーバーは動作し続けます。 |
| `storage.size` of CloudNativePG | Expands the volumes, without a restart. | 볼륨 확장, 재시작 없음. | 扩展卷，不会重启。 | 擴充磁碟區，不會重新啟動。 | ボリュームを拡張します。再起動はしません。 |

### Hostname field

| | |
|---|---|
| en | Hostname of the route to X. If the cluster has a domain, the hostname is set to Y.&lt;domain> and cannot be changed. If this field is empty, the cluster has no domain. In that case, enter the hostname that the cluster administrator assigned to the project Y. |
| ko | X 라우트의 호스트 이름입니다. 클러스터에 도메인이 있으면 Y.&lt;도메인>으로 자동 설정되며 변경할 수 없습니다. 비어 있으면 클러스터에 도메인이 없는 것이므로, 클러스터 관리자가 Y 프로젝트에 지정한 호스트 이름을 입력하세요. |
| zh | X 路由的主机名。集群有域名时，自动设置为 Y.&lt;域名>，且不可更改。如果为空，说明集群没有域名，请输入集群管理员分配给项目 Y 的主机名。 |
| tc | X 路由的主機名稱。叢集有網域時，會自動設定為 Y.&lt;網域>，且無法變更。如果此欄位為空，表示叢集沒有網域，請輸入叢集管理員指派給專案 Y 的主機名稱。 |
| ja | Xのルートのホスト名です。クラスターにドメインがある場合は、Y.&lt;ドメイン>に自動設定され、変更できません。空の場合はクラスターにドメインがないため、クラスター管理者がプロジェクトYに割り当てたホスト名を入力してください。 |

### Capacity field

| | |
|---|---|
| en | Capacity of X's volume, such as 20Gi. The volume stores Y. |
| ko | Y을(를) 저장하는 X 볼륨의 용량입니다(예: 20Gi). |
| zh | X 卷的容量，例如 20Gi。该卷用于存放 Y。 |
| tc | X 磁碟區的容量，用於存放 Y，例如 20Gi。 |
| ja | Yを保存するXのボリュームの容量です(例: 20Gi)。 |

### Label of a number

| | |
|---|---|
| en | X replicas |
| ko | X 복제본 수 |
| zh | X 副本数 |
| tc | X 複本數 |
| ja | Xのレプリカ数 |

### A Secret in the outputs

| | |
|---|---|
| en | The Secret that holds X, under the key N. |
| ko | X이(가) 들어 있는 시크릿입니다(키 이름: N). |
| zh | 存放 X 的保密字典，键为 N。 |
| tc | 存放 X 的祕密，鍵為 N。 |
| ja | XをキーNに保存したシークレットです。 |

### A page on the shared gateway

| | |
|---|---|
| en | X is available through the cluster's shared gateway. |
| ko | X에는 클러스터의 공유 게이트웨이를 통해 접속할 수 있습니다. |
| zh | X 通过集群的共享网关访问。 |
| tc | X 透過叢集的共用閘道提供。 |
| ja | Xはクラスターの共有ゲートウェイで公開されます。 |

In ko, the particle follows how the name before it is read: `비밀번호는`, `Qwen3-8B를`. `은(는)` and the like stand here for that choice, and never in a text.

## Never

Forms that are wrong in every text of the catalog. A test reads this table and fails where a text has one. The console's glossaries have such tables too, for its own texts.

| Language | Never | Use instead |
|---|---|---|
| en | `picks them up` | uses them again |
| en | `picks it up` | uses it again |
| en | `host name` | hostname |
| en | `without the Internet` | without Internet access |
| en | `Pod Security profile` | Pod Security level |
| en | `grows by itself` | what scales it, or that you set the number |
| ko | `은(는)` | The particle that fits the name |
| ko | `을(를)` | The particle that fits the name |
| ko | `이(가)` | The particle that fits the name |
| ko | `십시오` | 하세요 |
| ko | `데이터셋` | 데이터 세트 |
| ko | `재설치` | 다시 설치 |
| ko | `쿠버네티스` | Kubernetes |
| ko | `릴리즈` | 릴리스 |
| ko | `어플리케이션` | 애플리케이션 |
| ko | `컨텐츠` | 콘텐츠 |
| ko | `엑세스` | 액세스 |
| ko | `첫 관리자` | 초기 관리자 |
| zh | `应用栈` | 堆栈 |
| zh | `账号` | 账户 |
| zh | `登录验证` | 登录认证 |
| zh | `丛集` | 集群 |
| zh | `伺服器` | 服务器 |
| zh | `登入` | 登录 |
| zh | `映像档` | 镜像 |
| zh | `磁碟` | 卷 |
| tc | `應用堆疊` | 堆疊 |
| tc | `集群` | 叢集 |
| tc | `默認` | 預設 |
| tc | `服務器` | 伺服器 |
| tc | `數據` | 資料 |
| tc | `信息` | 資訊 |
| tc | `創建` | 建立 |
| tc | `運行` | 執行 |
| tc | `端口` | 連接埠 |
| tc | `用戶名` | 使用者名稱 |
| tc | `帳號` | 帳戶 |
| tc | `儲存庫` | 存放庫 |
| tc | `令牌` | 權杖, or 詞元 for a language model |
| tc | `護欄` | 防護機制 |
| ja | `サインイン` | ログイン |
| ja | `再インストール` | 再度インストール |
| ja | `にしたがって` | に従って |
| ja | `メインのサーバー` | プライマリサーバー |
| ja | `回避の試み` | 脱獄の試み |
| ja | `ポッド` | Pod |
| ja | `することができます` | できます |
| ja | `ストレージクラス` | StorageClass |
