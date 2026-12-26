# ADR-66: 非 prechecks 操作逐 role 交互确认

- 状态：已确认
- 日期：2026-12-16
- 决策者：架构师 ④
- 前置：[ADR-65 分发器默认值改为只读](./ADR-65-分发器默认值改为只读.md)、[ADR-43 全量逻辑入 role](./ADR-43-全量逻辑入role.md)

## 背景

用户提出：`group_vars/all.yml` 需要一个全局开关，只控制**非 prechecks** 操作；
开启后，每个 role 开始执行前要用户确认是否继续。

动机：生产环境的一次 `deploy.sh deploy` 会连续收敛几十个 role（装包、写配置、启服务、
改防火墙、HA 切换、迁移），操作者有时只想跑其中一部分，或想在每个组件前重新评估。
只读的 `prechecks` 不需要确认——它无副作用，应该保持顺畅。

## 决策

1. **全局开关**：`winter_ops_confirm_each_role`，默认 `false`（完全非交互，CI/cron 安全）。
   站点配置在 `group_vars/all.yml`，模板在 `group_vars/all.yml.example`，可用 `-e` 临时覆盖。
2. **作用范围**：仅当开关为 `true` **且** `winter_ops_action != 'precheck'` 时生效。
   覆盖所有有副作用的动作：`deploy` / `destroy` / `verify` / `reconfigure` / `upgrade`
   及全部操作切片（HA、扩缩容、迁移）。
3. **确认机制**：公共 task `deploy/tasks/confirm-role.yml`，用 `ansible.builtin.pause` 弹出提示，
   带上角色名与即将执行的动作。入口两处：
   - 26 个 `roles/<role>/tasks/main.yml`：在分发器之前插入确认
   - `site.yml` 的 19 个 `include_role tasks_from:` 操作 play：在 include 之前插入确认
     （这些 play 绕过 main.yml 分发器，必须单独覆盖）
4. **交互语义**（依据 Ansible 官方文档）：`pause` **不把输入文本当作决策**——
   按 Enter 继续；要中止须 `Ctrl+C` 然后按 `a`；提前继续按 `Ctrl+C` 然后 `c`。
   输入 `no` 并不会中止。提示文案已据此明确写出。
5. **TTY 前提**：`pause` 需要交互式终端。默认关闭保证 CI/cron/后台任务不挂死；
   `deploy.sh` 不做 TTY 检测，是否开启由操作者负责判断。

## 影响范围

- 新增 `deploy/tasks/confirm-role.yml`（公共确认 task）
- 26 个 `roles/<role>/tasks/main.yml`（分发器前插确认；顺带修正 ADR-65 遗留的 "fall back to deploy" 注释）
- `deploy/site.yml`（19 个操作 play 前插确认）
- `deploy/group_vars/all.yml.example` 与 `all.yml`（新增开关，默认 false）
- 两份 role 文档补说明；`docs/README.md` 索引新增 ADR-66

## 验证

- 静态（2026-12-16 已做）：全部 YAML 可解析；26 个 main.yml 均含确认 include；
  site.yml 19 个 `include_role` 前均有确认；Jinja 括号检查通过（两处 `}}` 在注释 JSON 示例中，非表达式）。
- 真机（2026-12-26 已补验，192.168.101.189）：
  1. 开关关闭：`prechecks`/`deploy` 无 pause，行为与变更前一致（deploy 幂等复跑 `changed=0`）
  2. 开关开启 + `deploy`（`-e winter_ops_confirm_each_role=true`）：弹出
     `About to run action "deploy" on role 'os-init'...`，回车继续，部署正常完成
  3. 开关开启 + `prechecks`：确认 task `skipped=2`，未暂停——只读操作不受门控
  注：`Ctrl+C`+`a` 中止路径需真实 TTY 人工操作，本次通过管道回车验证的是"继续"路径。

## 回滚

`git revert <this>` 还原全部改动；无数据迁移。
紧急情况下也可不回滚代码，直接把 `winter_ops_confirm_each_role: false` 恢复非交互行为。

Refs: ADR-65, ADR-43, AGENTS.md §0.13
