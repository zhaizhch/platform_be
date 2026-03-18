# localfvt 黑盒测试框架

## 简介

localfvt，顾名思义，就是这个框架主要支持的是黑盒测试。框架的主要工作是将 platform 服务中的众多进程启动起来，研发人员可以编写相关的测试用例，从外部表现方面来验证 platform 服务的正确性。

localfvt 测试框架主要有以下特性：

- 支持本地并发执行：localfvt 在本地将涉及的进程启动起来，并建立进程间的关联关系；测试 case 之间的运行环境基本独立，可以并行运行互不干扰。
- 尽量使用真实的进程：与 unittest 采用 mock 不同，localfvt 的测试对象，一般就是计划用于线上生产环境的产出物，尽可能真实模拟线上环境；
- 支持跨模块的联合测试：localfvt 会将所有模块启动起来，系统内部的跨模块调用都是真实发生的；因此可以用于多模块的联合测试；
- 测试用例的管理：基于成熟的 pytest 框架编写，可以采用 pytest 支持的方式进行测试用例，比如进行测试用例的分类、分级等；支持诸如 skip、xfail 等基本功能；

## 使用要点

localfvt 是在 pytest 测试框架的基础上构建的。因此，绝大多数 pytest 的功能都可以直接使用。编写 localfvt 用例需要做如下几件事情：

- 如果创建了一个新的模块，需要增加一个 yaml 描述文件，告诉 localfvt 这个模块的一些诸如模块名、启动命令、grpc stub 等基本信息；具体见[编写模块描述 yaml](#how-to-write-module-desc)一节；
- 在编写 case 的过程中，通过 case 参数列表中的 Context 对象去访问 localfvt 构建好的服务。具体见[编写测试用例](#how-to-write-cases)一节；
- 通过 pytest 命令执行测试用例。具体见[执行测试用例](#how-to-invoke-cases);
- 如果运行失败，localfvt 框架会进行环境的备份，可以参考[失败 case 的问题定位](#how-to-debug)一节中的信息了解如何进行。

### <a name="how-to-write-module-desc"></a> 编写模块描述

在 build/package 下，需要提供一段 yaml 描述文件，告诉 localfvt 框架如何操作。比如，demo 中的 calc server 就有这么一段描述：

```yaml
name: &Name PlatformCenter
kind: grpc-server
meta:
  ports:
    grpc: 7080
    restful: 80
  # 环境变量配置
  env:
    PLATFORM_MODE: "development"
exposes:
  grpc:
    kind: grpc-endpoint
    port: ${meta.ports.grpc}
    services:
      - name: QuotaManagerService
        pystub: aipilot.v2.platformcenter.quotamanager.quota_pb2_grpc:QuotaManagerServiceStub
      - name: JobManagerService
        pystub: aipilot:v2.platformcenter.jobmanager.jobmanager_pb2_grpc:JobManagerServiceStub
  restful:
    kind: http-endpoint
    port: ${meta.ports.restful}

commands:
  start:
    cmds:
      - ./bin/platformcenter
    flags:
      service-port: ${meta.ports.grpc}
      gateway-port: ${meta.ports.restful}
      config-path: configs/**/[^.]*.yaml
      internal-job-manager-endpoint: ${JobManagerServer:exposes.grpc}

localfvt:
  scope: case
  patches:
    - action: allocate-port
      target: meta.ports.grpc
    - action: allocate-port
      target: meta.ports.metrics
    - action: allocate-port
      target: meta.ports.restful
    - action: local-endpoint
      target: commands.start.flags.internal-job-manager-endpoint
    - action: append-kv-pairs
      target: commands.start.flags
      values:
        log-level: 0
```

这段描述中主要有以下几个比较重要的内容：

- name: 主要用于引用、定位这个模块。一般而言这个定位有两个场景，一个是在 case 中，通过 Context 对象的方法(比如 ctx.grpc_server("PlatformCenter"))获取具体启动后的模块实例；另一种场景是其他模块的描述文件，引用了这个模块下的某个内容。
- kind: 声明这个模块的具体类型，比如这里告诉 localfvt，此模块是一个 grpc-server 类型的模块。
- meta: 详细的模块参数，具体参数需求根据 kind 类别有所不同。大多数情况下可以依葫芦画瓢的写。比如，对于 grpc-server 来说，需要告诉 localfvt 框架关于如何启动(通过 commands.start)、对外暴露的 endpoint 列表(exposes)，以及 endpoint 上绑定的 service 列表(exposes.\<expose_name\>.services)及如何进行 rpc 访问等(exposes.\<expose_name\>.pystub)。
- localfvt: localfvt 框架需要的一些补充信息。比如该 module 实例的生命周期范围(global、session、case)，在构建前需要对文件原始内容做的 patch 动作等。localfvt 在执行的时候，会先运行 patches 下的动作（比如上面的含义是分配端口填入 meta.ports.grpc 覆盖掉默认值），然后用改写后的内容进行下一步动作。

这个模块描述后续将不仅仅用在 localfvt 中，因此其中的 meta 部分，需要将信息尽可能的写全。比如，后续做自动化部署的时候，可能增加一个 helm 的与 localfvt 同级别的 section，然后用外部脚本解析生成 helm 包的部署描述。

在写这个描述的时候，有以下几点需要注意：

- 服务监听端口：meta 里面写的数值，建议是后续线上系统将使用的默认值；但在 localfvt 运行的过程中，由于存在并发运行的场景，因此需要通过 localfvt.patches 中的声明，将 listen 端口改写成随机生成的端口号。在 localfvt 中是通过“allocate-port”这个 patch action 实现的。如上述案例中，localfvt 会将 grpc 服务 的监听端口(meta.ports.grpc)，从默认值 7080 改写某个运行期分配的值，而后通过启动参数传递给 grpc-server 进程（commands.start.flags.service-port)；
- 通过\$\{meta.\<path\>\}的方式，引用同一个文件下的其他位置的数值，比如\$\{meta.ports.grpc\}，就将 7080 作为启动参数传递给了 start 命令；对于静态内容的引用，也可以用 yaml 原生支持的关联语法来写，比如示例中的 &Name 和\*Name，都对应着“PlatformCenter”这个字符串；
- 通过\$\{<module_name>:exposes.\<method\>}形式，引用其他模块中的 exposes 下的某个路径下的数值。比如上述\$\{JobManagerServer:exposes.grpc\}，就是告诉 PlatformCenter，需要获取 JobManagerServer 这个服务的 grpc 端口号。这里的\<module_name\>就是模块声明中的 name 属性的数值。在运行时，localfvt 会从 name=JobManagerServer 的描述文件中，读取出 exposes.grpc 的数值填入当前位置。
- 在 localfvt 运行的过程中，框架遵循如下顺序执行引用的改写替换：
    - 首先执行 localfvt 的 patches 下的动作，比如先分配端口，写入 meta 中的具体字段；比如上述 case 中先把 meta.ports.grpc 的值改成分配的值；
    - 执行本描述文件内的引用解析。这时候，启动命令中用写的${meta.ports.grpc}读取到的是前一步改动过后的；
    - 在全部描述文件的前面两步都执行完以后，开始执行跨模块的文件引用解析。

> localfvt 框架实现要点:
>
> - 这段对 meta 信息的改写逻辑，在 test/localfvt/framework/instance_meta.py 内实现；
> - 对于端口的动态分配，在/tmp 下会有一个 filelock 目录，其中的每个文件表示对某个 port 进行加锁，避免并行执行的 case 间出现 race。具体参考 test/localfvt/framework/utils 中的实现。

### <a name="how-to-write-cases"></a> 编写测试用例

在用户通过 pytest 执行测试用例的时候，localfvt 框架会将 bazel 构建产出的 bins.tar 解压后作为基准环境，在每个 case 执行的时候 copy 到一个独立的临时目录（具体来说，在 output/localfvt-\<uuid\>目录下)，而后按需启动模块。用户的 case 将可以从 ctx 参数(这个是框架定义的一个 pytest 的 fixture)来与启动完毕的服务进行交互。

一个典型的测试用例如下：

```
    @pytest.mark.smoke
    def test_jm_service(self, ctx):
        """ Job Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        ctx.start_all()

        client = platformcenter.client(endpoint="restful")

        req_body = {"nativeCluster": "cluster001",
                    "name": "queue001",
                    "description": "test",
                    "creatorId": 1,
                    "users": [1, 2]}

        status, _, res_body = client.post("/api/v1/queue", body=req_body)
        print(res_body)
        assert status == 200 
```

这里面有几个比较重要的点需要注意：

- 可以通过 pytest.mark 对测试用例打 mark 标注。常见的标注包括：
    - smoke: 表示这个 case 是冒烟测试用例，一般表示该 case 是系统最基本的功能；
    - manual: 表示这个 case 是手动测试用例，需要人工干预或特殊环境，不在自动化测试中运行
    - todo: 未完成的测试用例，还需要 review
    - skip: 告知框架可以跳过（有一些高级用法，比如告知框架“这个 case 只在 windows 环境下执行"，具体看 pytest 写法）; skip 的 case 在执行的时候，会显示"s"
    - xfail: 已知的会失败的 case，出于某些原因并未修复。这些 case 在执行的时候会显示黄色的小写"x"；如果 xfail 的 case 通过了，会变成大写的“X”。这个标记一般可用于 TDD 开发等，比如张三根据场景需求，预先写了一个 case，标记成了 xfail 后提交进代码仓库；李四实现了场景以后，执行，就会发现这个 case 从小写“x"变成大写“X”,就可以去掉 xfail 标记了；
    - bugfix: 告知阅读者，这个 case 曾经是一个真实发生的 bug
- case 可以通过 context 对象，获取具体的模块名称。比如上述 case 中，ctx.grpc_server("PlatformCenter")，就拿到了 PlatformCenter 的 grpc-server。而后将其启动起来。
- 对于 grpc 来说，protobuf 可以直接在 case 内通过 import 命令拿到 message 结构体的 python 版本后使用，然后通过调用 client()拿到对应的 client 端 stub 后直接 call 服务；

> 生成的 Protobuf python 版，是在 Makefile 中用 protoc 命令做的。其结果放置在 output/pb2_py/目录下。


> localfvt 框架实现要点：
>
> - localfvt 的执行其实是基于 pytest 的 fixture 机制实现的。如果进行 localfvt 开发、扩展，建议先完整阅读 pytest 中的 fixture 的介绍（url: [How to use fixtures](https://docs.pytest.org/en/7.1.x/how-to/fixtures.html))。localfvt 实现的 ctx fixture 和 pytest 的 hook 等，在 test/localfvt/conftest.py 内。
> - 在 localfvt 中，每一个 kind 的模块类型，都有一个 class 具体负责。比如 kind=grpc-server 的实现，在 test/localfvt/framework/grpc_server.py 中，许多实现可以直接看相应的代码了解，并不复杂；
> - 测试运行的上下文，包含 global、session、case 三级。用户每一次执行 pytest 命令，都有且仅有一个 Global 级别的上下文（比如全局仅会启动一个 mysql-server）；并发执行的时候，每个进程会是一个 session（比如，mysql-database 会在每个 session 建立一个 Database）；然后 session 内按顺序逐个执行 case，每个 case 执行前创建 case 里面看到的 Context 对象，并在送入 case 函数前 reset session 级别对象的状态。localfvt 框架的许多逻辑，均在处理这些 context 对象的生命周期问题。
> - localfvt 的并发执行，使用 pytest-xdist 插件，在本地采用多进程的方式运行。该插件其实可以远程并发执行（比如扔到 k8s 集群内），后续可以考虑引入；

### <a name="how-to-invoke-cases"></a> 执行测试用例

在有了 case 集以后，日常开发中，常见的操作命令包括以下几个：

#### Makefile 预定义测试集

在 Makefile 中，包括了 localfvt-smoke 和 localfvt-all 两个基本的测试命令；前者只运行被打上了@pytest.mark.smoke 标签的测试用例；后者运行全部用例。

- 在发起 PR 前进行本地编译测试的时候，一般建议直接敲 make 触发编译打包、unittest 和 localfvt-smoke 测试

```shell
    $ make 
```

- 如果想看下自己的改动是否对所有历史的 case 有破坏，执行 make citest 触发完整的测试：

```shell
    $ make citest
```

- 如果想快速运行测试（跳过依赖安装和构建，仅修改测试用例的场合）
```shell
    $ make localfvt
```

- 如果想运行手动测试用例

```shell
    $ make manual
```

#### 运行选择的 case

localfvt 是基于 pytest 写的，因此可以使用 pytest 提供的一系列功能来选择需要执行的 case 或者 case 集合。一般常见的有以下方式：

```shell
    $ source venv/bin/activate                                # 激活虚拟环境

    $ pytest .                                                # 执行全部case
    $ pytest -k "jm"                                          # 执行名称中带某关键字的case（相当于做了个模糊查询），如果执行指定case
    $ pytest test/localfvt/platformcenter/test_jm.py          # 执行指定.py文件下的case
    $ pytest test/localfvt/platformcenter                     # 执行指定目录下的所有case
    $ pytest test/localfvt/platformcenter/test_jm.py::TestJobManager                  # 执行指定class下的所有case
    $ pytest test/localfvt/platformcenter/test_jm.py::TestJobManager::test_jm_service # 执行指定case
    $ pytest -k test_jm_service                               # case名无重名的话，直接用-k更舒服一些
    $ pytest -m "not smoke"                                   # 可以通过-m和一个bool表达式选择某些case，比如这里的意思是执行非smoke的测试用例
    $ pytest -m "smoke"                                       # 只执行冒烟测试用例
    $ pytest -m "manual"                                      # 只执行手动测试用例
    $ pytest -m "not manual"                                  # 执行除手动测试用例外的所有用例
```

具体触发的方式还很多，可以直接看 pytest [官方的说明](https://docs.pytest.org/en/7.1.x/how-to/usage.html)。

### <a name="how-to-debug"></a> 失败 case 的问题定位

每次执行 pytest 命令，框架会在 output 下建立一个形如 localfvt-\<uuid\>的目录，以及更新 output/localfvt-last 一个软链。失败的测试用例，会将运行时的工作目录，整体 copy 到 output/localfvt-last/fails/\<case\>下。一般而言，可以进入到这个目录中进行问题定位。

一般定位主要通过如下信息：

- 该备份目录下的 logs/、configs/等目录下的内容。保留的是程序运行的信息。
- grpc-server 启动后，会把进程的 stdout、stderr 重定向到\<server_name\>.{stdout, stderr}文件下供定位问题使用（主要是处理 panic）。
- 测试用例抛出的异常，会被框架捕获并将调用 stack 写入 output/localfvt-last/fails/\<case_name\>/failure_info 文件中。

如果在 case 中使用 python 的 print 信息，在失败时候屏幕上会打印信息。如果单独执行失败的 case 的时候想让其打印内容，可以执行：

```shell
    $ pytest -n 0 -s -k test_jm_service
```

这个命令中的‘-n 0'告知 pytest 框架不并发执行；-s 告知直接将 print 的内容输出到 stdout 中不捕获。

如果失败的 case 太多，只希望逐个进行调试，可以通过增加 "-x" 参数，让 pytest 框架在遇到第一个失败 case 的时候停下来：

```shell
    $ pytest . -x
```

或者进入PDB单步调试 (必须非并发执行)
```shell
    $ pytest --pdb -n0 -k test_rtm.py                     # 失败后进入PDB
    $ pytest --trace -n0 -k test_serving_task_create      # 测试开始时进入PDB
```
