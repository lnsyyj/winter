# ADR-65: role 分发器默认值改为只读（fail-safe）

- 状态：已确认
- 日期：2026-12-16
- 决策者：架构师 ④
- 前置：[ADR-43 全量逻辑入 role](./ADR-43-全量逻辑入role.md)

## 背景

ADR-43 建立了 `roles/<role>/tasks/main.yml` 的一行分发器：

```yaml
- ansible.builtin.include_tasks: "{{ winter_ops_action | default('deploy') }}.yml"
```

用户 review 时指出：默认值 `deploy` 是**有副作用**的动作——一旦有人绕过 `deploy.sh` 直接跑
`ansible-playbook site.yml`（例如排查问题时手工执行、或忘了带 `-e winter_ops_action=...`），
就会在没有任何显式确认的情况下进入部署收敛：装包、写配置、启服务、改防火墙。

这违反 fail-safe 原则：**未明确指定动作时，应退到只读，而不是退到有副作用**。

## 决策

1. **所有 role 分发器的默认值改为只读动作**：
   - 23 个有 `precheck.yml` 的 role：`default('deploy')` → `default('precheck')`
   - `reconfigure` / `upgrade`：无 `precheck.yml`，默认指向各自的 `validate.yml`（只读配置校验）
   - `verify`：无 `precheck.yml`，默认指向 `acceptance.yml`（只读验收）
2. **同步 `system-checks/tasks/deploy.yml` 的守卫**：
   `when: winter_ops_action | default('precheck') != 'precheck'`（语义不变，默认值对齐）。
3. **正常路径不受影响**：`deploy.sh` 始终通过
   `set -- "$@" -e "winter_ops_action=$TASK_ACTION"` 显式注入动作（见 `deploy.sh` §Actions），
   所以 `./deploy.sh deploy -t <tag>` 仍走 deploy，`prechecks` 仍走 precheck。
   默认值只在**绕过 deploy.sh** 时生效——那正是需要 fail-safe 的场景。
4. **操作 tag 不受影响**：`site.yml` 里的 HA/扩缩容/迁移等 play 用
   `include_role: tasks_from: <slice>` 直接指定 task 文件，不经过 main.yml 分发器。

## 影响范围

- 26 个 `roles/<role>/tasks/main.yml` + 1 个 `system-checks/tasks/deploy.yml`
- 两份 role 文档的 §0.2 需同步说明"默认值是只读"
- 无 inventory、group_vars、模板、site.yml 变更

## 验证

- 静态（2026-12-16 已做）：26 个 role 默认值分布 23 `precheck` / 2 `validate` / 1 `acceptance`；
  `grep "default('deploy')" deploy/roles/` 无残留；全部 YAML 可解析；
  3 个特殊 role 的默认目标文件存在。
- 真机（2026-12-26 已补验，192.168.101.189）：
  * `./deploy.sh prechecks -t os-init` → `ok=9 changed=0 failed=0`（显式 precheck 正确路由）
  * `./deploy.sh deploy -t os-init` → `ok=10 changed=1 failed=0`（显式 deploy 正确路由，装齐 17 个系统工具包）
  * 绕过 `deploy.sh` 直接 `ansible-playbook site.yml -t os-init`（不带 `-e winter_ops_action`）
    → 执行 `Precheck system init | ...` 只读任务，`ok=9 changed=0 failed=0`，未发生任何部署——
    fail-safe 默认值生效。

## 回滚

`git revert <this>` 会还原 26 个 main.yml 与文档；无数据迁移。
回滚后默认值恢复为 `deploy`（即回到 fail-open 状态，不推荐）。

Refs: ADR-43, AGENTS.md §0.13（部署按正规流程）
