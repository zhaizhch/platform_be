本次升级的核心目标是将**交互式开发环境（JupyterLab）** 作为训练任务的**前置探索与准备阶段**，并与现有的**训练管理（TM）** 流程深度融合。用户可以在JupyterLab中进行代码调试、数据探索和模型验证，然后将验证通过的代码或参数一键提交为正式的、可被控制器管理的训练任务。

---

### **文件编号：UCI-B13-2026XX-XXXX (v2.6)**
### **版本页**
| 版本 | 日期 | 修订内容 | 修订人 | 审核 | 批准 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **2.6** | **2026-03-30** | **集成JupyterLab交互式开发环境，新增Notebook管理及与训练流程的联动。** | **率治国** |  |  |
| 2.0 | 2026-03-23 | 初始版本 | 率治国 |  |  |


---

### **系统概述**
#### **目的和范围**
在私有云环境智算软件平台2.0的基础上，深度集成JupyterLab作为核心的交互式开发工具。本次升级（v2.6）旨在为用户提供一个从**探索、开发、调试到大规模训练**的无缝工作流。用户可以在JupyterLab中编写、调试代码，并利用平台资源进行实验性运行，验证通过后，可将当前Notebook的代码、环境配置和依赖的数据集一键转换为一个标准的训练任务，由训练管理（TM）模块接管，进行全生命周期管理。本设计文档将详细说明JupyterLab的集成方式、与TM模块的交互、数据模型变更及接口设计。

### **术语和缩略语**
| 序号 | 术语和缩略语 | 定义或解释 |
| :---: | :--- | :--- |
| 1 | TM | Training Management/训练管理 |
| 2 | API Server | 指训练对外服务 |
| 3 | **JupyterLab** | **一个基于Web的交互式开发环境，用于代码编写、数据探索和实验** |
| 4 | **Notebook** | **JupyterLab中的一个核心单元，以**`.ipynb`**格式存储，包含代码、文本和可视化输出。** |
| 5 | **SDK** | **提供python SDK，用户可以在notebook环境中进行调用平台现有API的能力。** |
| 6 | **Notebook Controller** | **新增的控制器，专门负责管理用户Notebook实例的全生命周期（创建、启动、停止、删除）。** |


---

### **总体设计**
#### **模块功能概述**
在2.0版本功能基础上，新增或增强以下功能：

1. **Notebook管理**：提供创建、编辑，启动、停止、删除和访问JupyterLab实例的能力。用户可以选择镜像、资源配置（CPU/GPU）、挂载的数据集和代码存储。
2. **统一管理视图**：在平台的统一工作空间中，用户可以看到自己的Notebook实例和训练任务，并进行统一管理。
3. **交互式开发与调试**：用户通过浏览器直接访问JupyterLab，进行代码开发、数据探索和模型调试。支持实时查看运行日志和资源监控（Metrics）。
4. **资源与数据关联**：Notebook实例和训练任务共享底层的存储管理、AI运行时和Kubernetes资源，确保数据（代码、数据集、模型）的连通性和一致性。
5. **“一键转训练”**：在JupyterLab环境中，提供插件或工具，允许用户将当前Notebook的运行环境、代码（打包）和参数配置，一键提交给TM模块，创建一个正式的、可扩缩容的训练任务。  
  
tips：镜像保存时的极短多次commit

#### **界面设计要求**
| 序号 | 页面要求 | 等级 |
| :---: | :--- | :---: |
| 1 | **Notebook 创建/编辑/详情页面**：支持选择镜像、资源规格（CPU/GPU/内存）、数据集挂载、代码存储位置（Git/云盘）。 | **P0** |
| 2 | **Notebook 实例列表**：展示用户创建的Notebook实例状态、运行时长、资源规格，提供“打开”、“停止”、“删除”等操作入口。 | **P0** |
| 3 | **JupyterLab 工作区**：提供完整的JupyterLab Web UI，并与平台IAM、存储管理模块集成，实现单点登录和文件系统挂载。 | **使用Jupyter产品** |


#### **软件响应要求**
+ **Notebook实例创建**：期望在**10秒**内完成Pod的调度和启动。 （排除第一次拉镜像，已预热过）
+ **JupyterLab访问**：页面加载时间应小于**3秒**，代码执行响应时间取决于用户代码。
+ **“一键转训练”**：从点击提交到返回训练任务ID应在**1-3秒**内完成（不含Job创建）。



---

### **模块总体结构**
#### **软件技术架构**
在2.0架构基础上，新增或修改如下：

1. **API Server [训练管理服务]**：
    - **新增**：Notebook实例管理的RESTful API（创建、编辑，列表，查询、删除、启动/停止）。
    - **修改**：训练创建接口，增加 `source_notebook_id` 字段。
2. **训练控制器 [训练控制器]**：薄controller，仍放在api-server
    - **鉴权**：启动实例时，检查用户是否拥有相关打开权限。
    - **监听**：监听Notebook Pod的运行状态，更新数据库中的Notebook实例状态。
3. **SDK服务：**
    - **交互**：提供python SDK针对科学家在调试过程中与系统核心能力进行交互

---

### **软件开发要求**
+ **操作系统**：Linux
+ **运行模式**：B/S 模式
+ **主要开发语言**：Golang，python
+ **主要开发工具**：goland
+ **数据库**：Postgresql

---

### **软件功能设计**
#### **软件功能架构**


![画板](https://cdn.nlark.com/yuque/0/2026/jpeg/64092570/1774579342707-427c9aba-da61-4c24-8ca0-5754170cabf6.jpeg)

  
右侧封装改成app-server

#### **涉及功能范围：**
1 创建实例：根据用户输入进行鉴权，校验，quota预检查，通过后入库。  
2 启动实例：调用jm创建相关k8s资源  
	Deployment ：包含镜像/数据集/模型/存储等用户输入  
	Service ：创建 jupyterlab-{uuid} 的Service  
	envoy ：打开实例的域名统一为 {endpoint}/notebooks/open/uuid， 这样Envoy会拦截所       有/notebooks/open的url， 并将每个请求的元数据（headers）发送给这个服务，服务返回允许或拒绝的决策。除了拦截器之外，需要实现envoy/service/auth/v3/external_auth.proto接口进行业务自定义鉴权校验。  
  
tips ：JupyterLab的logo是否可以更改

3 编辑/详情/列表：当用户需要进行元数据修改时，可以进行编辑，杀掉deployment后重启；处在半状态中的，停止中/启动中/不建议进行编辑。  
4 停止：停止服务为清理掉deployment/service/ingress等资源。（停止提示是否保存镜像）  
5 删除 ：进行控制层面资源释放/负载平面的数据软删除 （先停再删）  
6 SDK能力：提供保存模型，list 镜像/模型/数据集/队列，发起训练等。（尽量覆盖全要素查询）

#### <font style="color:rgb(15, 17, 21);background-color:rgb(237, 243, 254);"></font>训练状态机
沿用2.0版本的设计，新增Notebook实例的状态机（类似训练任务）：



![画板](https://cdn.nlark.com/yuque/0/2026/jpeg/64092570/1774581740223-9122fcef-ca29-4b85-a31e-80311483955a.jpeg)

---

### **核心设计点**
#### **鉴权：**
![画板](https://cdn.nlark.com/yuque/0/2026/jpeg/64092570/1774429467735-22a3a6d3-d1b5-479c-a4e8-ad82e95447b9.jpeg)

1 不用追加

#### 可用/不可用状态演变
![画板](https://cdn.nlark.com/yuque/0/2026/jpeg/64092570/1774429731946-077ceb13-ed68-46f9-aff9-51acfc1b5a47.jpeg)



方案1 ： 使用Prometheus配置告警规则  
方案2 ：使用redis的list或者zset

#### git能力提供
![画板](https://cdn.nlark.com/yuque/0/2026/jpeg/64092570/1774496778692-267d38a1-39ce-48ce-8788-ff9f422cdba6.jpeg)

方案一缺点：

+ **<font style="color:rgb(15, 17, 21);">每次新建 Notebook 实例都需要重新生成密钥</font>**<font style="color:rgb(15, 17, 21);">：Pod 销毁后，私钥丢失，用户必须重新执行 </font>`<font style="color:rgb(15, 17, 21);background-color:rgb(235, 238, 242);">ssh-keygen</font>`<font style="color:rgb(15, 17, 21);"> 并再次将公钥添加到 Git 服务。如果用户频繁创建/销毁 Notebook，会非常繁琐。</font>
+ **<font style="color:rgb(15, 17, 21);">密钥管理混乱</font>**<font style="color:rgb(15, 17, 21);">：用户在 Git 服务上会留下大量废弃的公钥，长期积累会增加管理负担。</font>

方案二缺点：

+ **<font style="color:rgb(15, 17, 21);">存储固定增加成本</font>**<font style="color:rgb(15, 17, 21);">：增加存储管理成本及清理复杂度。</font>

<font style="color:rgb(15, 17, 21);">方案三：</font>

+ <font style="color:rgb(15, 17, 21);">插件安装</font>

| <font style="color:rgb(0, 0, 0);">插件名称</font> | <font style="color:rgb(0, 0, 0);">功能描述</font> | <font style="color:rgb(0, 0, 0);">安装方式</font> |
| --- | --- | --- |
| <font style="color:rgb(0, 0, 0);">@jupyterlab/git</font> | <font style="color:rgb(0, 0, 0);">Git版本控制集成</font> | `<font style="color:rgb(0, 0, 0);">pip install jupyterlab-git</font>` |
| <font style="color:rgb(0, 0, 0);">@krassowski/jupyterlab-lsp</font> | <font style="color:rgb(0, 0, 0);">IDE级代码智能提示</font> | `<font style="color:rgb(0, 0, 0);">pip install 'python-lsp-server[all]' jupyterlab-lsp</font>` |
| <font style="color:rgb(0, 0, 0);">@jupyterlab/toc</font> | <font style="color:rgb(0, 0, 0);">自动生成目录导航</font> | `<font style="color:rgb(0, 0, 0);">jupyter labextension install @jupyterlab/toc</font>` |
| <font style="color:rgb(0, 0, 0);">@jupyter-widgets/jupyterlab-manager</font> | <font style="color:rgb(0, 0, 0);">交互式控件支持</font> | `<font style="color:rgb(0, 0, 0);">pip install ipywidgets jupyterlab-widgets</font>` |
| <font style="color:rgb(0, 0, 0);">jupyterlab-plotly</font> | <font style="color:rgb(0, 0, 0);">Plotly图表原生渲染</font> | `<font style="color:rgb(0, 0, 0);">pip install plotly jupyterlab-plotly</font>` |
| <font style="color:rgb(0, 0, 0);">@jupyterlab/debugger</font> | <font style="color:rgb(0, 0, 0);">可视化调试器</font> | `<font style="color:rgb(0, 0, 0);">pip install xeus-python jupyterlab-debugger</font>` |


#### <font style="color:rgb(15, 17, 21);">sdk技术方案对比</font>
![画板](https://cdn.nlark.com/yuque/0/2026/jpeg/64092570/1774508581469-622300ee-9af8-45de-a8a9-1abd1b062bcf.jpeg)

##### SDK项目结构
```plain
platform_sdk/
├── __init__.py
├── model_manager.py
├── train_manager.py
├── client.py        # API客户端
└── utils.py
```

#####  构建pip包
编写`setup.py`或`pyproject.toml`，将包发布到私有PyPI或直接复制到镜像中。

##### 镜像打包
```dockerfile
FROM jupyter/base-notebook:latest
# 复制SDK源码
COPY platform_sdk /opt/conda/lib/python3.10/site-packages/platform_sdk/
# 或通过pip安装
RUN pip install --no-cache-dir platform-sdk==1.0.0 --index-url https://pypi.example.com/simple

```

##### 用户使用
 吗，。/  
我我了是都  
以保存模型为例

```python
# 在 Notebook 中
from platform_sdk import PlatformClient

# 初始化 SDK（自动从环境变量读取凭证）
client = PlatformClient()  # 自动读取环境变量

# 训练完模型后，一行代码保存
client.save_model(
    name="my-bert-finetuned",
    model=model,           # PyTorch/TensorFlow 模型对象
    tokenizer=tokenizer,   # 可选
    version="v1.0",
    description="在业务数据上微调的BERT"
```



---

### **数据设计 **
#### **复用 ： 当前训练表，job_type为notebook**
---

### **接口设计 **
+ `POST /api/v1/notebooks/` 创建实例
+ `PUT /api/v1/notebooks/{notebook_id}` 修改
+ `GET /api/v1/notebooks` : 获取Notebook实例列表。
+ `GET /api/v1/notebooks/{notebook_id}` : 获取Notebook实例详情（含访问URL）。
+ `DELETE /api/v1/notebooks/{notebook_id}` : 删除Notebook实例。
+ `POST /api/v1/notebooks/{notebook_id}/start` : 启动一个已停止的Notebook实例。
+ `POST /api/v1/notebooks/{notebook_id}/stop` : 停止一个运行的Notebook实例。
+ `GET /api/v1/notebooks/open/{notebook_id}` : 获取Notebook实例列表。

---

### **安全性设计**
在2.0基础上，新增Notebook安全设计：

+ **访问控制**：Notebook实例通过Ingress暴露，需要集成平台的IAM系统进行认证。用户只能访问自己的或工作空间内授权的Notebook。
+ **网络隔离**：Notebook Pod运行在用户/项目的专属命名空间内，并通过网络策略限制其访问其他非必要的服务。
+ **Token管理**：JupyterLab内部运行的服务（如终端、文件访问）需要与平台Token进行同步或使用短期有效的服务账号Token，以保证长时间运行的任务（如训练提交）不会因Token过期而失败。

---

### **性能设计**
+ **Notebook启动优化**：使用镜像预热技术，在空闲节点上预拉取常用的JupyterLab基础镜像，以减少Pod启动时间。
+ **存储性能**：确保挂载给Notebook的PVC（持久卷声明）使用高性能存储类型（如SSD），以保证I/O密集型任务的体验。

---

### **可靠性和可用性设计**
#### **Notebook控制器的HA**
+ Notebook控制器本身是无状态的，可以通过设置多副本（>1）和Leader选举机制（如使用 `client-go` 的leaderelection）来保证高可用。只有成为Leader的控制器实例才会执行实际的监听和资源创建/删除操作。
+ 当Leader实例宕机时，其他副本会通过选举成为新的Leader，继续工作。

#### **故障恢复**
+ **Pod异常退出**：K8s的Deployment会自动重启Pod。控制器需监听到Pod重启事件，并更新数据库中的`restart_count`。如果重启次数超过阈值，则更新状态为`Failed`。
+ **存储挂载失败**：控制器需要检查Pod是否因存储挂载问题而无法启动，并将错误信息记录到数据库，通过API返回给用户。
+ **“一键转训练”的可靠性**：提交训练任务的请求应具有幂等性。如果提交过程中网络中断，用户可重试提交。训练API Server应能识别`source_notebook_id`和时间戳组合，避免创建重复的训练任务。

---

### **其他非功能性需求**
+ **中英文支持**：Notebook管理界面和插件UI需支持中英文。
+ **追溯关系**：训练任务的详情页应包含“来源Notebook”的链接，点击后可直接跳转到对应的Notebook实例（如果实例未删除），方便用户追溯模型的开发历史。  
  
  
统计需求：  
sdk - terminal  
管理员行为

