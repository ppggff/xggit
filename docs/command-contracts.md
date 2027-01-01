# 当前命令注册合同（自动生成）

清单对照各功能的声明与运行时登记生成。运行 `./scripts/go.sh run ./scripts/command-contracts -write` 更新，省略 `-write` 检查差异。新增交互时同步更新[功能状态约定](feature-state-contract.md)。

查询只读取已有数据，不改变业务状态。操作沿原请求、目标和任务发布回执。合同说明允许的变更，实际结果以回执和结束状态为准。附带状态由该次执行协调。恢复时不重放操作。

## 稳定声明与路线

组合的成功步骤都提供 `requestId`、`commandId`、`status`。下表列出其余可能产生的值，是否存在取决于本次实际结果。`page`、`repository` 来自确认的目标或到达页，`commit` 只表示提交，`path` 是仓库内路径。子组合使用自己的执行身份和末步的业务输出。缺少显式引用的结果会在消费前停止。组合只运行允许参与的步骤。组撤销还要求同一仓库和有效的逆向条件，查询不产生逆向记录。

| ID | 正式处理器 | 目标准入 | 逆向 | 可用策略 | 主要状态 | 实际结果 | 组合执行 | 组合条件输出 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| about.link | feature:about.link | resolved-target | none | about-link | about | external-output | 普通步骤 | actionId |
| activity.configure | feature:activity.configure | resolved-target | none | base | activity-animation | auxiliary | 普通步骤 | actionId |
| activity.panel | feature:activity.panel | resolved-target | none | base | activity-panel | auxiliary | 普通步骤 | actionId |
| app.about | feature:app.about | resolved-target | none | base | about | auxiliary | 普通步骤 | actionId |
| app.restart | feature:app.restart | resolved-target | none | restart | update-restart | update-restart | 仅单独执行 | actionId |
| app.updates | feature:app.updates | resolved-target | none | base | update-restart | update-restart | 普通步骤 | actionId |
| artifact.export | feature:artifact.export | resolved-target | none | base | external-output | external-output | 普通步骤 | actionId |
| artifact.open | feature:artifact.open | explicit-or-foreground | none | page-creation | workspace | repository | 普通步骤 | actionId, repository, page |
| automation.configure | feature:automation.configure | resolved-target | none | base | settings | auxiliary | 普通步骤 | actionId |
| automation.context | feature:automation.context | foreground | none | observation | observation | observation | 只读，可入组 |  |
| automation.report | feature:automation.report | resolved-target | none | base | cli-report | auxiliary | 普通步骤 | actionId |
| automation.status | feature:automation.status | foreground | none | observation | observation | observation | 只读，可入组 |  |
| blame.columns | feature:blame.columns | explicit-or-foreground | none | base | tab-layout | reading | 普通步骤 | actionId, repository, page |
| blame.move | feature:blame.move | resolved-target | none | result-selection | history | selection | 普通步骤 | actionId, repository, page, commit, path |
| blame.open | feature:blame.open | resolved-target | none | result-selection | history | selection | 普通步骤 | actionId, repository, page, commit, path |
| blame.select | feature:blame.select | resolved-target | none | result-selection | history | selection | 普通步骤 | actionId, repository, page, commit, path |
| catalog.activate | feature:catalog.activate | explicit-or-foreground | none | catalog-write | catalog | catalog | 仅单独执行 | actionId, repository, page |
| catalog.add | feature:catalog.add | explicit-or-foreground | none | catalog-write | catalog | catalog | 普通步骤 | actionId, repository, page |
| catalog.close | feature:catalog.close | resolved-target | none | catalog-closure | catalog | catalog | 普通步骤 | actionId, repository, page |
| catalog.draft | feature:catalog.draft | resolved-target | none | catalog-write | catalog | catalog | 普通步骤 | actionId |
| catalog.edit | feature:catalog.edit | explicit-or-foreground | none | catalog-edit | catalog | catalog | 普通步骤 | actionId, repository, page |
| catalog.filter | feature:catalog.filter | resolved-target | none | catalog-panel | catalog | catalog | 普通步骤 | actionId |
| catalog.open | feature:catalog.open | resolved-target | none | catalog-panel | catalog | catalog | 普通步骤 | actionId |
| catalog.profile.draft | feature:catalog.profile.draft | resolved-target | none | catalog-write | catalog | catalog | 普通步骤 | actionId |
| catalog.profile.select | feature:catalog.profile.select | resolved-target | none | catalog-panel | catalog | catalog | 普通步骤 | actionId |
| catalog.remove | feature:catalog.remove | resolved-target | none | catalog-closure | catalog | catalog | 普通步骤 | actionId, repository, page |
| catalog.restore | feature:catalog.restore | resolved-target | none | catalog-closure | catalog | catalog | 普通步骤 | actionId, repository |
| catalog.section | feature:catalog.section | resolved-target | none | catalog-panel | catalog | catalog | 普通步骤 | actionId |
| catalog.select | feature:catalog.select | resolved-target | none | catalog-panel | catalog | catalog | 普通步骤 | actionId |
| clipboard.copy | feature:clipboard.copy | resolved-target | none | base | external-output | external-output | 普通步骤 | actionId, repository, page, path |
| code.search | feature:code.search | explicit-or-foreground | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| collaboration.client | feature:collaboration.client | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId |
| collaboration.draft | feature:collaboration.draft | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| collaboration.draft.discard | feature:collaboration.draft.discard | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| collaboration.grant | feature:collaboration.grant | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| collaboration.management | feature:collaboration.management | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId |
| collaboration.revoke | feature:collaboration.revoke | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| collaboration.view | feature:collaboration.view | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| commands.definition.archive | feature:commands.definition.archive | resolved-target | none | base | command-definitions | command-definitions | 普通步骤 | actionId |
| commands.definition.binding | feature:commands.definition.binding | resolved-target | none | base | command-definitions | command-definitions | 普通步骤 | actionId |
| commands.definition.discard | feature:commands.definition.discard | resolved-target | none | base | command-definitions | command-definitions | 普通步骤 | actionId |
| commands.definition.draft | feature:commands.definition.draft | resolved-target | none | base | command-definitions | command-definitions | 普通步骤 | actionId |
| commands.definition.edit | feature:commands.definition.edit | resolved-target | none | base | command-definitions | command-definitions | 普通步骤 | actionId |
| commands.definition.editor | feature:commands.definition.editor | resolved-target | none | base | command-definitions | command-definitions | 普通步骤 | actionId |
| commands.definition.input | feature:commands.definition.input | resolved-target | none | base | command-definitions | command-definitions | 普通步骤 | actionId |
| commands.definition.new | feature:commands.definition.new | resolved-target | none | base | command-definitions | command-definitions | 普通步骤 | actionId |
| commands.definition.save | feature:commands.definition.save | resolved-target | none | base | command-definitions | command-definitions | 普通步骤 | actionId |
| commands.definition.step | feature:commands.definition.step | resolved-target | none | base | command-definitions | command-definitions | 普通步骤 | actionId |
| commands.definition.validate | feature:commands.definition.validate | foreground | none | observation | observation | observation | 只读，可入组 |  |
| commands.form | feature:commands.form | resolved-target | none | base | command-panel | auxiliary | 普通步骤 | actionId |
| commands.library.filter | feature:commands.library.filter | resolved-target | none | base | command-panel | auxiliary | 普通步骤 | actionId |
| commands.library.open | feature:commands.library.open | resolved-target | none | base | command-panel | auxiliary | 普通步骤 | actionId |
| commands.library.select | feature:commands.library.select | resolved-target | none | base | command-panel | auxiliary | 普通步骤 | actionId |
| commands.open | feature:commands.open | resolved-target | none | base | command-panel | auxiliary | 普通步骤 | actionId |
| commands.output | feature:commands.output | resolved-target | none | command-output | command-panel | auxiliary | 普通步骤 | actionId |
| commands.sequence.cancel | feature:commands.sequence.cancel | resolved-target | none | base | sequence-history | command-definitions | 仅单独执行 | actionId |
| commands.sequence.result | feature:commands.sequence.result | foreground | none | observation | observation | observation | 只读，可入组 |  |
| comment.edit | feature:comment.edit | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| comment.locate | feature:comment.locate | explicit-or-foreground | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| comment.reply | feature:comment.reply | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| comment.restore | feature:comment.restore | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| comment.retract | feature:comment.retract | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| comparison.configure | feature:comparison.configure | explicit-or-foreground | none | base | file-reading | reading | 普通步骤 | actionId, repository, page |
| comparison.inspect | feature:comparison.inspect | foreground | none | base | file-reading | reading | 普通步骤 | actionId, repository, page |
| comparison.pin | feature:comparison.pin | explicit-or-foreground | none | page-creation | workspace | repository | 普通步骤 | actionId, repository, page |
| comparison.swap | feature:comparison.swap | explicit-or-foreground | none | comparison-swap | file-reading | reading | 普通步骤 | actionId, repository, page |
| connection.configure | feature:connection.configure | foreground | none | shared-profile | catalog | catalog | 普通步骤 | actionId |
| connection.probe | feature:connection.probe | foreground | none | shared-profile | catalog | catalog | 普通步骤 | actionId |
| connection.remove | feature:connection.remove | foreground | none | shared-profile | catalog | catalog | 普通步骤 | actionId |
| content.find | feature:content.find | foreground | none | content | reader | reader | 普通步骤 | actionId, repository, page |
| content.find.close | feature:content.find.close | foreground | none | content | reader | reader | 普通步骤 | actionId, repository, page |
| content.find.move | feature:content.find.move | foreground | none | content | reader | reader | 普通步骤 | actionId, repository, page |
| content.goto | feature:content.goto | foreground | none | content | reader | reader | 普通步骤 | actionId, repository, page |
| content.goto.apply | feature:content.goto.apply | foreground | none | content | reader | reader | 普通步骤 | actionId, repository, page |
| content.goto.close | feature:content.goto.close | foreground | none | content | reader | reader | 普通步骤 | actionId, repository, page |
| detail.mode | feature:detail.mode | explicit-or-foreground | none | reading | file-reading | reading | 普通步骤 | actionId, repository, page |
| diagnostics.cancel | feature:diagnostics.cancel | resolved-target | none | diagnostic | log-console | cancel | 普通步骤 | actionId |
| diagnostics.clean | feature:diagnostics.clean | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.close | feature:diagnostics.close | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.copy | feature:diagnostics.copy | resolved-target | none | diagnostic | external-output | external-output | 普通步骤 | actionId |
| diagnostics.detail.close | feature:diagnostics.detail.close | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.export | feature:diagnostics.export | resolved-target | none | diagnostic | external-output | external-output | 普通步骤 | actionId |
| diagnostics.filter | feature:diagnostics.filter | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.filters.clear | feature:diagnostics.filters.clear | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.find | feature:diagnostics.find | foreground | none | diagnostic | log-console | reader | 普通步骤 | actionId |
| diagnostics.find.close | feature:diagnostics.find.close | foreground | none | diagnostic | log-console | reader | 普通步骤 | actionId |
| diagnostics.find.move | feature:diagnostics.find.move | foreground | none | diagnostic | log-console | reader | 普通步骤 | actionId |
| diagnostics.follow | feature:diagnostics.follow | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.open | feature:diagnostics.open | resolved-target | none | diagnostic-open | log-console | log-console | 普通步骤 | actionId |
| diagnostics.operations | feature:diagnostics.operations | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.refresh | feature:diagnostics.refresh | resolved-target | none | diagnostic-read | log-console | log-console | 普通步骤 | actionId |
| diagnostics.section | feature:diagnostics.section | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.select | feature:diagnostics.select | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.settings | feature:diagnostics.settings | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.task | feature:diagnostics.task | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diagnostics.wrap | feature:diagnostics.wrap | resolved-target | none | diagnostic | log-console | log-console | 普通步骤 | actionId |
| diff.context | feature:diff.context | resolved-target | none | diff-context | file-reading | reading | 普通步骤 | actionId, repository, page |
| diff.expand | feature:diff.expand | resolved-target | none | diff-context | file-reading | reading | 普通步骤 | actionId, repository, page |
| diff.navigate | feature:diff.navigate | resolved-target | none | base | file-reading | reading | 普通步骤 | actionId, repository, page |
| editor.configure | feature:editor.configure | resolved-target | none | base | editor-options | reading | 普通步骤 | actionId, repository, page |
| execution.configure | feature:execution.configure | foreground | none | shared-profile | catalog | catalog | 普通步骤 | actionId |
| execution.remove | feature:execution.remove | foreground | none | shared-profile | catalog | catalog | 普通步骤 | actionId |
| favorite.move | feature:favorite.move | resolved-target | none | base | repository-preferences | preferences | 普通步骤 | actionId, repository |
| favorite.set | feature:favorite.set | resolved-target | favorite | base | repository-preferences | preferences | 可按条件组撤销 | actionId, repository |
| file.blame | feature:file.blame | explicit-or-foreground | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| file.history | feature:file.history | explicit-or-foreground | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| file.history.configure | feature:file.history.configure | explicit-or-foreground | none | reading-presentation | file-reading | reading | 普通步骤 | actionId, repository, page |
| file.load | feature:file.load | explicit-or-foreground | none | reading-presentation | file-reading | reading | 普通步骤 | actionId, repository, page |
| file.select | feature:file.select | resolved-target | none | reading | file-reading | selection | 普通步骤 | actionId, repository, page, path |
| file.side | feature:file.side | explicit-or-foreground | none | reading | file-reading | reading | 普通步骤 | actionId, repository, page |
| file.view | feature:file.view | resolved-target | none | reading | file-reading | reading | 普通步骤 | actionId, repository, page |
| files.columns | feature:files.columns | explicit-or-foreground | none | base | tab-layout | reading | 普通步骤 | actionId, repository, page |
| files.filter | feature:files.filter | resolved-target | none | files | file-reading | reading | 普通步骤 | actionId, repository, page |
| files.layout | feature:files.layout | resolved-target | none | files | file-reading | reading | 普通步骤 | actionId, repository, page |
| files.scope | feature:files.scope | resolved-target | none | files | file-reading | reading | 普通步骤 | actionId, repository, page |
| files.sort | feature:files.sort | resolved-target | none | files | file-reading | reading | 普通步骤 | actionId, repository, page |
| git.configure | feature:git.configure | foreground | none | execution-configuration | execution-configuration | execution-configuration | 普通步骤 | actionId |
| git.probe | feature:git.probe | foreground | none | execution-configuration | execution-configuration | execution-configuration | 普通步骤 | actionId |
| history.background | feature:history.background | resolved-target | none | reading-presentation | history | reading | 普通步骤 | actionId, repository, page |
| history.columns | feature:history.columns | explicit-or-foreground | none | base | tab-layout | reading | 普通步骤 | actionId, repository, page |
| history.condition.remove | feature:history.condition.remove | explicit-or-foreground | condition | base | history | reading | 可按条件组撤销 | actionId, repository, page |
| history.filter.add | feature:history.filter.add | explicit-or-foreground | filter | history-input | history | reading | 可按条件组撤销 | actionId, repository, page |
| history.filters.clear | feature:history.filters.clear | explicit-or-foreground | filter | history-input | history | reading | 可按条件组撤销 | actionId, repository, page |
| history.find | feature:history.find | resolved-target | none | reading-presentation | history | reading | 普通步骤 | actionId, repository, page |
| history.fold | feature:history.fold | explicit-or-foreground | none | history-fold | history | reading | 普通步骤 | actionId, repository, page |
| history.graph.spacing | feature:history.graph.spacing | resolved-target | none | base | settings | auxiliary | 普通步骤 | actionId |
| history.latest | feature:history.latest | resolved-target | none | base | history | selection | 普通步骤 | actionId, repository, page, commit, path |
| history.load | feature:history.load | explicit-or-foreground | none | history-load | history | reading | 普通步骤 | actionId, repository, page |
| history.locate | feature:history.locate | resolved-target | none | base | history | selection | 普通步骤 | actionId, repository, page, commit, path |
| history.main | feature:history.main | explicit-or-foreground | none | base | history | reading | 普通步骤 | actionId, repository, page |
| history.order | feature:history.order | explicit-or-foreground | filter | base | history | reading | 普通步骤 | actionId, repository, page |
| history.redo | feature:history.redo | foreground | none | redo | undo | undo | 仅单独执行 | actionId, repository, page |
| history.related.open | feature:history.related.open | explicit-or-foreground | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| history.scope | feature:history.scope | explicit-or-foreground | scope | history-scope | history | reading | 可按条件组撤销 | actionId, repository, page |
| history.search | feature:history.search | explicit-or-foreground | filter | history-input | history | selection | 可按条件组撤销 | actionId, repository, page, commit, path |
| history.select | feature:history.select | foreground | none | base | history | selection | 普通步骤 | actionId, repository, page, commit, path |
| history.undo | feature:history.undo | foreground | none | undo | undo | undo | 仅单独执行 | actionId, repository, page |
| identity.search | feature:identity.search | explicit-or-foreground | filter | base | workspace | repository | 普通步骤 | actionId, repository, page |
| image.zoom | feature:image.zoom | resolved-target | none | reading-presentation | file-reading | reading | 普通步骤 | actionId, repository, page |
| interface.zoom | feature:interface.zoom | resolved-target | none | base | settings | auxiliary | 普通步骤 | actionId |
| layout.detail | feature:layout.detail | resolved-target | none | reading | file-reading | reading | 普通步骤 | actionId, repository, page |
| layout.panel | feature:layout.panel | resolved-target | none | base | workspace | reading | 普通步骤 | actionId, repository, page |
| layout.reset | feature:layout.reset | explicit-or-foreground | none | base | tab-layout | reading | 普通步骤 | actionId, repository, page |
| layout.resize | feature:layout.resize | resolved-target | none | base | workspace | reading | 普通步骤 | actionId, repository, page |
| markdown.diagram | feature:markdown.diagram | resolved-target | none | base | file-reading | reading | 普通步骤 | actionId, repository, page |
| markdown.toc | feature:markdown.toc | resolved-target | none | reading-presentation | file-reading | reading | 普通步骤 | actionId, repository, page |
| message.open | feature:message.open | resolved-target | none | base | command-panel | auxiliary | 普通步骤 | actionId |
| navigation.back | feature:navigation.back | explicit-or-foreground | none | back | workspace | repository | 普通步骤 | actionId, repository, page |
| navigation.files.activate | feature:navigation.files.activate | explicit-or-foreground | none | version-files | version-files | reading | 普通步骤 | actionId, repository, page, path |
| navigation.files.cancel | feature:navigation.files.cancel | resolved-target | none | version-files | version-files | reading | 普通步骤 | actionId |
| navigation.files.close | feature:navigation.files.close | resolved-target | none | version-files | version-files | reading | 普通步骤 | actionId |
| navigation.files.configure | feature:navigation.files.configure | resolved-target | none | version-files | version-files | reading | 普通步骤 | actionId |
| navigation.files.filter | feature:navigation.files.filter | resolved-target | none | version-files | version-files | reading | 普通步骤 | actionId |
| navigation.files.load | feature:navigation.files.load | explicit-or-foreground | none | version-files | version-files | reading | 普通步骤 | actionId, repository, page |
| navigation.files.open | feature:navigation.files.open | resolved-target | none | version-files | version-files | reading | 普通步骤 | actionId |
| navigation.files.select | feature:navigation.files.select | resolved-target | none | version-files | version-files | reading | 普通步骤 | actionId |
| navigation.forward | feature:navigation.forward | explicit-or-foreground | none | forward | workspace | repository | 普通步骤 | actionId, repository, page |
| navigation.input | feature:navigation.input | resolved-target | none | base | navigator | auxiliary | 普通步骤 | actionId |
| navigation.open | feature:navigation.open | resolved-target | none | base | navigator | auxiliary | 普通步骤 | actionId |
| navigation.recent.open | feature:navigation.recent.open | explicit-or-foreground | none | base | workspace | repository | 仅单独执行 | actionId, repository, page, path |
| navigation.select | feature:navigation.select | resolved-target | none | base | navigator | auxiliary | 普通步骤 | actionId |
| notification.history | feature:notification.history | resolved-target | none | base | command-panel | auxiliary | 普通步骤 | actionId |
| operations.clear | feature:operations.clear | resolved-target | none | base | operation-history | auxiliary | 普通步骤 | actionId |
| operations.diagnostics | feature:operations.diagnostics | resolved-target | none | base | operation-history | auxiliary | 普通步骤 | actionId |
| operations.filter | feature:operations.filter | resolved-target | none | base | operation-history | auxiliary | 普通步骤 | actionId |
| operations.open | feature:operations.open | resolved-target | none | base | operation-history | auxiliary | 普通步骤 | actionId |
| operations.receipts | feature:operations.receipts | foreground | none | base | observation | observation | 只读，可入组 |  |
| operations.select | feature:operations.select | resolved-target | none | base | operation-history | auxiliary | 普通步骤 | actionId |
| page.activate | feature:page.activate | resolved-target | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| page.cancel | feature:page.cancel | resolved-target | none | page-cancel | task-lifetime | cancel | 普通步骤 | actionId, repository, page |
| page.close | feature:page.close | resolved-target | close-page | page-close | workspace | repository | 可按条件组撤销 | actionId, repository, page |
| page.query.retry | feature:page.query.retry | explicit-or-foreground | none | query-retry | workspace | repository | 普通步骤 | actionId, repository, page |
| page.refresh | feature:page.refresh | explicit-or-foreground | none | page-refresh | workspace | repository | 普通步骤 | actionId, repository, page |
| page.top | feature:page.top | resolved-target | none | reading-presentation | page-list-reading | reading | 普通步骤 | actionId, repository, page |
| panel.close | feature:panel.close | resolved-target | none | base | command-panel | auxiliary | 普通步骤 | actionId |
| reader.control | feature:reader.control | foreground | none | base | reader | reader | 普通步骤 | actionId, repository, page |
| repo.activate | feature:repo.activate | resolved-target | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| repo.browse | feature:repo.browse | resolved-target | none | repository-browse | repository-browser | auxiliary | 普通步骤 | actionId |
| repo.close | feature:repo.close | resolved-target | none | repository-close | workspace | repository | 普通步骤 | actionId, repository, page |
| repo.draft | feature:repo.draft | resolved-target | none | base | settings-draft | auxiliary | 普通步骤 | actionId |
| repo.open | feature:repo.open | explicit-or-foreground | none | repository-open | workspace | repository | 仅单独执行 | actionId, repository, page |
| repo.source.configure | feature:repo.source.configure | explicit-or-foreground | none | shared-profile | catalog | catalog | 普通步骤 | actionId, repository, page |
| repo.source.select | feature:repo.source.select | explicit-or-foreground | none | shared-profile | catalog | catalog | 普通步骤 | actionId, repository, page |
| repo.ssh.dialog | feature:repo.ssh.dialog | resolved-target | none | base | settings-draft | auxiliary | 普通步骤 | actionId |
| repo.ssh.help | feature:repo.ssh.help | resolved-target | none | ssh-help | external-output | external-output | 普通步骤 | actionId |
| repo.ssh.open | feature:repo.ssh.open | explicit-or-foreground | none | ssh-open | workspace | repository | 仅单独执行 | actionId, repository, page |
| repo.ssh.probe | feature:repo.ssh.probe | foreground | none | execution-configuration | execution-configuration | execution-configuration | 普通步骤 | actionId |
| results.export | feature:results.export | resolved-target | none | base | external-output | external-output | 普通步骤 | actionId |
| results.open | feature:results.open | explicit-or-foreground | none | page-creation | workspace | repository | 普通步骤 | actionId, repository, page |
| search.columns | feature:search.columns | explicit-or-foreground | none | base | tab-layout | reading | 普通步骤 | actionId, repository, page |
| search.input | feature:search.input | resolved-target | none | reading-presentation | history | reading | 普通步骤 | actionId, repository, page |
| search.navigate | feature:search.navigate | resolved-target | none | result-selection | history | selection | 普通步骤 | actionId, repository, page, commit, path |
| search.open | feature:search.open | explicit-or-foreground | none | result-selection | workspace | repository | 普通步骤 | actionId, repository, page |
| search.record.manage | feature:search.record.manage | resolved-target | none | base | repository-preferences | preferences | 普通步骤 | actionId, repository |
| search.replay | feature:search.replay | explicit-or-foreground | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| search.select | feature:search.select | resolved-target | none | result-selection | history | selection | 普通步骤 | actionId, repository, page |
| settings.apply | feature:settings.apply | foreground | none | execution-configuration | execution-configuration | execution-configuration | 普通步骤 | actionId |
| settings.edit | feature:settings.edit | resolved-target | none | base | settings-draft | auxiliary | 普通步骤 | actionId |
| settings.open | feature:settings.open | resolved-target | none | settings-open | settings-draft | auxiliary | 普通步骤 | actionId |
| sidebar.configure | feature:sidebar.configure | resolved-target | none | base | sidebar-view | preferences | 普通步骤 | actionId, repository, page |
| sidebar.navigate | feature:sidebar.navigate | foreground | none | workspace-modal | workspace | repository | 普通步骤 | actionId, repository, page, commit, path |
| stash.open | feature:stash.open | explicit-or-foreground | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| submodule.open | feature:submodule.open | explicit-or-foreground | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| tag.open | feature:tag.open | resolved-target | none | base | workspace | repository | 普通步骤 | actionId, repository, page, commit |
| task.cancel | feature:task.cancel | resolved-target | none | any-task | task-lifetime | cancel | 普通步骤 | actionId, repository, page |
| theme.apply | feature:theme.apply | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.cancel | feature:theme.cancel | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.delete | feature:theme.delete | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.draft | feature:theme.draft | resolved-target | none | theme-draft | theme | theme | 普通步骤 | actionId |
| theme.duplicate | feature:theme.duplicate | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.edit | feature:theme.edit | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.editor | feature:theme.editor | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.export | feature:theme.export | resolved-target | none | theme-file | external-output | external-output | 普通步骤 | actionId |
| theme.filter | feature:theme.filter | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.group | feature:theme.group | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.import | feature:theme.import | foreground | none | theme-file | theme | theme | 普通步骤 | actionId |
| theme.preview | feature:theme.preview | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.reset | feature:theme.reset | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.role.move | feature:theme.role.move | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.role.select | feature:theme.role.select | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.save | feature:theme.save | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| theme.select | feature:theme.select | resolved-target | none | theme-edit | theme | theme | 普通步骤 | actionId |
| thread.create | feature:thread.create | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| thread.delete | feature:thread.delete | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| thread.get | feature:thread.get | resolved-target | none | observation | observation | observation | 只读，可入组 |  |
| thread.list | feature:thread.list | resolved-target | none | observation | observation | observation | 只读，可入组 |  |
| thread.reopen | feature:thread.reopen | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| thread.resolve | feature:thread.resolve | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| todo.archive | feature:todo.archive | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| todo.create | feature:todo.create | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| todo.create-from-thread | feature:todo.create-from-thread | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| todo.get | feature:todo.get | resolved-target | none | observation | observation | observation | 只读，可入组 |  |
| todo.item.open | feature:todo.item.open | resolved-target | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| todo.list | feature:todo.list | resolved-target | none | observation | observation | observation | 只读，可入组 |  |
| todo.open | feature:todo.open | explicit-or-foreground | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| todo.restore | feature:todo.restore | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| todo.status | feature:todo.status | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| todo.update | feature:todo.update | resolved-target | none | base | collaboration | collaboration | 普通步骤 | actionId, repository, page |
| toolbar.configure | feature:toolbar.configure | resolved-target | none | base | settings | auxiliary | 普通步骤 | actionId |
| tree.expand | feature:tree.expand | resolved-target | none | base | workspace | reading | 普通步骤 | actionId, repository, page, path |
| tree.retry | feature:tree.retry | resolved-target | none | files | workspace | reading | 普通步骤 | actionId, repository, page, path |
| ui.commands | feature:ui.commands | foreground | none | observation | observation | observation | 只读，可入组 |  |
| ui.focus | feature:ui.focus | resolved-target | none | observation | workspace | reading | 普通步骤 | actionId, repository, page |
| ui.mark.clear | feature:ui.mark.clear | resolved-target | none | base | cli-marks | auxiliary | 普通步骤 | actionId |
| ui.mark.set | feature:ui.mark.set | resolved-target | none | base | cli-marks | auxiliary | 普通步骤 | actionId |
| ui.result | feature:ui.result | foreground | none | observation | observation | observation | 只读，可入组 |  |
| ui.show | feature:ui.show | resolved-target | none | base | workspace | repository | 普通步骤 | actionId, repository, page |
| ui.state | feature:ui.state | foreground | none | observation | observation | observation | 只读，可入组 |  |
| updates.cancel | feature:updates.cancel | resolved-target | none | updates | update-restart | cancel | 仅单独执行 | actionId |
| updates.check | feature:updates.check | resolved-target | none | updates | update-restart | update-restart | 仅单独执行 | actionId |
| updates.install | feature:updates.install | resolved-target | none | updates | update-restart | update-restart | 仅单独执行 | actionId |
| updates.recovery.reveal | feature:updates.recovery.reveal | resolved-target | none | updates | update-restart | update-restart | 仅单独执行 | actionId |
| workspace.open | feature:workspace.open | explicit-or-foreground | none | working-tree | workspace | repository | 普通步骤 | actionId, repository, page |
| worktree.activate | feature:worktree.activate | explicit-or-foreground | none | base | workspace | repository | 仅单独执行 | actionId, repository, page |

## 协作操作的请求与授权

字段旁的星号表示无条件必填。带 † 的字段只在本机或已核验的 CLI 发布路径可用，外部协作端点拒绝这些字段。授权列列出外部协作需要的权限，实际执行仍检查角色、归属、版本和授权。发布通道还要核对命令与完整输入。标有「意图」的键可由控件或组合步骤在执行时提供，直接写入须显式给键；同一次重试沿用原值。条件按最终选项求值，尚未解析的绑定留到执行前检查。

| 命令 | 外部权限 | CLI 发布 | 接受的参数 | 条件 |
| --- | --- | --- | --- | --- |
| todo.list | 已发布内容读取 |  | `repository`\*, `page`, `cursor`, `limit`, `status`, `kind`, `title` | 仅 kind 有值时 title 可用 |
| todo.get | 已发布内容读取 |  | `repository`\*, `page`, `target`\* |  |
| thread.list | 已发布内容读取 |  | `repository`\*, `page`, `cursor`, `limit`, `oid` |  |
| thread.get | 已发布内容读取 |  | `repository`\*, `page`, `target`\*, `cursor`, `limit` |  |
| todo.create | 发布内容 | 是 | `repository`\*, `page`, `title`\*, `body`, `oid`, `source`, `requestId`（意图）, `todoType`†, `itemChanges`†, `draftId`† | 仅 oid 有值时 source 可用 |
| todo.update | 编辑本人内容 | 是 | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `title`, `body`, `requestId`（意图）, `itemChanges`†, `markNumber`†, `viewToken`†, `draftId`†, `kind`† | title 必填，除非已提供 itemChanges 或 markNumber 或 kind<br>仅 markNumber 有值时 viewToken 必填<br>仅 draftId 有值时 kind 可用 |
| todo.status | 状态管理 |  | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `status`\*, `requestId`（意图） |  |
| todo.archive | 状态管理 |  | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `requestId`（意图） |  |
| todo.restore | 状态管理 |  | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `requestId`（意图） |  |
| todo.create-from-thread | 发布内容 |  | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `title`\*, `body`, `requestId`（意图）, `draftId`† |  |
| thread.create | 发布内容 | 是 | `repository`\*, `page`, `kind`\*, `body`\*, `oid`, `target`, `anchor`, `source`, `expectedRevision`, `requestId`（意图）, `draftId`† | oid 仅用于 kind ∈ commit, line, working, comparison<br>oid 必填于 kind ∈ commit<br>target 仅用于 kind ∈ todo, commit, repo<br>target 必填于 kind ∈ todo<br>anchor 仅用于 kind ∈ commit, line, working, comparison, repo<br>anchor 必填于 kind ∈ line, working, comparison<br>source 仅用于 kind ∈ commit, working, line<br>expectedRevision 仅用于 kind ∈ todo |
| thread.resolve | 状态管理 |  | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `requestId`（意图） |  |
| thread.reopen | 状态管理 |  | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `requestId`（意图） |  |
| thread.delete | 仅本机 |  | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `requestId`（意图） |  |
| comment.reply | 发布内容 | 是 | `repository`\*, `page`, `target`\*, `parent`, `body`\*, `expectedRevision`, `requestId`（意图）, `draftId`† |  |
| comment.edit | 编辑本人内容 |  | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `body`\*, `requestId`（意图）, `draftId`† |  |
| comment.retract | 编辑本人内容 |  | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `requestId`（意图） |  |
| comment.restore | 编辑本人内容 |  | `repository`\*, `page`, `target`\*, `expectedRevision`\*, `requestId`（意图） |  |
| collaboration.draft | 仅本机 |  | `repository`\*, `page`, `draftId`\*, `title`, `body`, `target`, `parent`, `anchor`, `expectedRevision`, `todoType`, `kind`, `oid`, `requestId`（意图） |  |
| collaboration.draft.discard | 仅本机 |  | `repository`\*, `page`, `draftId`\*, `kind`, `expectedRevision`, `requestId`（意图） | expectedRevision 仅用于 kind ∈ management<br>expectedRevision 必填于 kind ∈ management |
| collaboration.view | 仅本机 |  | `repository`\*, `page`, `kind`\*, `target`, `status`, `title`, `body`, `source`, `expectedRevision`, `reading` | target 仅用于 kind ∈ expand, collapse, scroll, select, edit, thread, resume, tag, branch, history-thread, history-confirm, find-mode, find-query, find-move<br>target 必填于 kind ∈ expand, collapse, select, resume, history-thread, history-confirm, find-mode, find-move<br>status 仅用于 kind ∈ filter, expand, collapse, scroll<br>status 必填于 kind ∈ expand, collapse, scroll<br>title 仅用于 kind ∈ filter, find-query<br>body 仅用于 kind ∈ scroll, split<br>body 必填于 kind ∈ scroll, split<br>source 仅用于 kind ∈ scroll<br>expectedRevision 仅用于 kind ∈ scroll<br>reading 仅用于 kind ∈ scroll |
| collaboration.client | 仅本机 |  | `repository`, `kind`\*, `title`, `target`, `expectedRevision`, `status`, `body`, `source` | title 仅用于 kind ∈ create<br>title 必填于 kind ∈ create<br>target 仅用于 kind ∈ scope, enable, disable, delete<br>target 必填于 kind ∈ scope, enable, disable, delete<br>expectedRevision 仅用于 kind ∈ scope, enable, disable, delete<br>status 仅用于 kind ∈ scope<br>status 必填于 kind ∈ scope<br>body 仅用于 kind ∈ scope<br>source 仅用于 kind ∈ scope |
| collaboration.management | 仅本机 |  | `repository`, `kind`\*, `target` | target 必填于 kind ∈ grants |
| collaboration.grant | 仅本机 |  | `repository`\*, `page`, `title`\*, `statusWrite` |  |
| collaboration.revoke | 仅本机 |  | `repository`\*, `page`, `target`\* |  |

## 状态、默认与保存恢复

| 合同 | 归属 | 查询字段 | 默认 | 保存 | 保存失败 | 恢复 |
| --- | --- | --- | --- | --- | --- | --- |
| about | current-run | panels.about, about, appVersion, build, channel | 面板关闭；版本、构建、渠道和发布说明来自运行中的应用包 | 面板与滚动位置不保存；浏览器交接只记录真实收据 | 无法读取发布说明时仍显示版本与链接；浏览器交接失败报告实际错误 | 每次启动读取当前包内说明；重新打开从顶部阅读，不重放链接 |
| activity-animation | application-settings | activity.animationEnabled | 活动动画默认启用，绘制仍遵守系统减弱动态效果偏好 | 明确提交后保存到应用设置。设置表单中的待提交值独立保存 | 保留原动画偏好、有效文件和未提交输入 | 安装偏好，不打开面板，不重启任何任务 |
| activity-panel | workspace, current-run | activity.open | 面板关闭，不影响活动动画 | 工作区 Panels.Activity 只保存面板可见性 | 保留原工作区快照和当前可见状态 | 安装可见性。新运行不沿用面板会话、待关闭请求和任务 |
| catalog | application-settings, repository, current-run | catalog, repositories, draftForms, sshConnections | 原repocatalog默认/来源身份及空独立草稿；活动Binding只当前运行 | 原catalog存储及workspace面板草稿；验证成功后正式提交 | 原条目/有效文件保持，保实际前缀/草稿；原执行失败 | 直接安装catalog与草稿；不探测/连接/提交来源，不借旧Binding续任务 |
| cli-marks | current-run, page | automation | 每位作者在本页初始没有标记 | 仅保留本次运行中的页与内容版本 | 保留原标记版本 | 重启不安装标记，切页后旧标记失效 |
| cli-report | current-run | automation.reportVisible, automation.usageCount, automation.feedbackCount, automation.usageActive, automation.feedbackActive | 预览关闭，本次连接的计数初始为空 | 预览只属于本次设置会话。清空先核对报告版本与收集开关，再发布本机连接的新周期 | 保留原报告、去重记录和版本 | 不恢复预览、计数或清空授权。是否收集仍由应用设置决定 |
| collaboration | repository, page | collaboration | empty; AI grants disabled | atomic collaboration shard index and page view workspace | previous data and draft retained | install saved data; never replay commands |
| command-definitions | application-settings, workspace, current-run | commandDefinitions, userShortcuts, readers, commandLibrary | 原定义目录/空新建草稿；Source与Reading唯一Core归属 | 原定义存储与workspace草稿/阅读；明确save才保存定义和绑定 | 保原已保存定义/绑定、未提交Source和实际前缀 | 直接安装定义/草稿/阅读；不保存草稿、不执行组合/步骤 |
| command-panel | workspace, current-run | commandForm, commandOutput, commandLibrary, panels, notifications | 原表单/空结果和面板默认；通知历史为空并收起 | 原workspace表单/阅读及最近50条通知历史；执行、当前弹出和通知展开不保存 | 保未提交参数和真实执行前缀、旧有效快照 | 直接安装只读历史及原表单/阅读，不重弹通知、执行选中命令或继续组合 |
| editor-options | application-settings, page | repositories.pages.effectiveOptions, settingsForm | 新页从应用偏好取得阅读选项，已有页沿用原值 | defaults 进入应用设置，page 只保存到该页的工作区阅读选项 | 保存偏好失败不安装新默认值，工作区写失败保留上一快照 | 分别安装默认值和页内值，保留显式关闭的选项，不重放编辑 |
| execution-configuration | application-settings, repository, current-run | settingsForm, git, sshProbe, catalog | preferences.Defaults()原Git/SSH默认；已应用、草稿与运行探测分离 | 原settings与catalog默认执行配置分步真实保存；探测/Binding不保存为动作 | 已保存settings前缀保留；catalog失败独立报告，旧有效目录不丢，明确重试补齐 | 直接装已应用配置/草稿/目录，独立启动读取；不重放probe/configure或借旧Binding续任务 |
| external-output | current-run | exportNotice, commandOutput, panels | 无待执行复制/导出；显式冻结原目标/载荷 | 只显式外部目标/实际收据；原面板关闭/Reading沿原workspace | 真实外部完成前缀保留；失败不得伪造输出或删除用户数据 | 不重放复制/导出/对话框，不保存资源任务 |
| file-reading | page, file, current-run | repositories.pages.reading, repositories.pages.comparison, repositories.pages.filesView, repositories.pages.selectedTarget, repositories.pages.displayedTarget | newPage原比较/changes/右侧/原文件阅读默认；省略保当前应用值 | 原workspace v2的模式、侧、预览/阅读/文件选中；pending与正文资源不保存 | 保最后已应用目标/正文及旧有效快照，原执行报告真实前缀 | 按保存目标独立读取/安装，再恢复阅读；不提交pending、不请求焦点 |
| history | repository, page, current-run | repositories.pages.historyWindow, repositories.pages.selectionState, repositories.pages.appliedQuery, repositories.pages.inputDrafts | newPage与defaults()的历史批量/自动限额；草稿、已应用Query分离 | 原workspace v2保存查询、选择/范围/fold和锚点；真实Undo按仓库保存 | 主读取未成功不换已应用查询/逆向；配对保存失败保真实前缀 | 原count/目标/阅读快照直接安装与读取；丢advance/record/MRU/旧操作 |
| log-console | application-settings, current-run | diagnostics, readers, panels | 原logconsole defaults和空已加载结果；阅读/过滤独立 | 原settings/workspace日志偏好、过滤和Reading；正文任务/PID不保存 | 原有效配置保持；清理/导出等外部实际前缀独立报告 | 直接装偏好/阅读，必要独立读取；不重放清理、复制或旧跟随任务 |
| navigator | application-settings, repository, current-run | navigator, repositories | 空输入/当前选择与defaults()的最近项限制 | 原workspace面板输入/阅读；settings最近/搜索记录只消费实际事实 | 保当前实际前缀及旧有效磁盘，报告失败 | 只装面板/最近记录，不激活结果或推进轨迹 |
| observation | current-run | token, commands, jobs | 当前已加载只读投影；无新业务默认值 | 不保存查询或执行动作 | 查询不写存储 | 观察直接安装后的状态，不启动业务执行 |
| operation-history | application-settings, current-run | operations, panels, diagnostics | 原operation/logconsole初值及实际历史记录 | 原operation存储和workspace面板过滤/阅读；记录只消费实际收据/终态 | 保真实已完成前缀及旧文件，明确记录保存失败 | 直接装历史及面板；不重执行记录、不重放清空/诊断打开 |
| original-execution-companions | application-settings, current-run | panels, navigator, layout, catalog, repositories, jobs | 默认无待消费附带意图；沿原prefs最近/工具栏统计和受限面板姿态 | 只消费实际原执行事实；最近/工具栏usage按原settings保存，面板/阅读按workspace v2 | 保主业务真实前缀及旧有效快照，原根报告附带失败；不创建新根或自动重试 | 直接安装已有最近/usage/面板姿态；不增统计、不重放关闭/激活/焦点 |
| page-list-reading | page | repositories.pages.reading, repositories.pages.collaboration | 新页面列表默认从顶部阅读 | 在工作区保存现有的列表阅读位置 | 保留上一份有效工作区快照和本次已发布位置 | 直接安装所在页的阅读位置，不重放双击或选择 |
| reader | page, file, current-run | readers, repositories.pages.reading, diagnostics, commandOutput, commandDefinitions | 各所属文档唯一Reading默认；原生组件私有IME/光标/Undo | 原页面/文件或所属面板的Reading；原生姿态仅受限回收 | 保旧有效快照和实际Reading前缀；失败不改变其它文档 | 直接安装原文档Reading，不执行查找/跳行/折叠命令 |
| repository-browser | application-settings, current-run | repositoryBrowser, catalog | 关闭；直接打开时从本地开始，管理选择沿原草稿来源；名称升序、无过滤、隐藏点目录，默认无历史 | 成功读取的目录按来源保存；确认管理选择只填写原草稿，草稿沿管理面板保存 | 读取失败保留同一来源上次目录；历史保存失败保留当前目录与原历史；过期草稿不提交 | 重启加载历史及原管理草稿，浏览面板默认关闭，不重放目录读取或选择 |
| repository-preferences | repository, application-settings | repositories, layout | defaults()/新仓库空收藏、原排序与侧栏偏好 | 原settings按仓库身份键及workspace v2；收藏增删/排序与真实逆向以既有Version1配对快照保存，实际发布后同步checkpoint | 准备/设置失败保原模型与栈；发布后会话失败保真实前缀/配对候选并明确失败 | 按实际settings hash直接安装偏好/排序/真实栈，未发布origin/latest不虚构；不重放收藏、移动、筛选或组合 |
| sequence-history | current-run, workspace | commandSequences.live, commandSequences.runs | 没有运行或历史 | 工作区只保存最近十条有界摘要，运行句柄和取消权限不落盘 | 保留旧快照和真实完成的步骤 | 只读安装历史。未结束的运行与步骤标为中断，不续跑或重放 |
| settings | application-settings, current-run | settingsForm, layout, git, automation, updates.automaticChecks | defaults()的已应用设置；自动检查默认开启；参数省略保现值 | 应用settings；规范化候选保存成功后发布，探测仅当前运行 | 旧有效磁盘及已应用设置保持，保原草稿/实际前缀，原执行失败 | 直接安装settings与独立草稿；不提交、不探测、不续任务 |
| settings-draft | application-settings, current-run | settingsForm, settingsNumbers, inputDrafts, panels, sshProbe | 从已应用设置派生，没有时用程序默认值；打开时从已应用值准备独立草稿；category缺省general，切分类保留整份草稿 | 原workspace inputs/面板姿态及SettingsCategory；分类仅保存会话，不写settings；仅明确apply/configure保存应用settings | 草稿保留，旧已应用设置和有效文件保持 | 直接装草稿/原生阅读，不提交/探测/焦点或连接 |
| sidebar-view | page | repositories.sidebarPreferences, repositories.pages.sidebar | 新页无筛选，显示全部。分组沿用各自默认排序 | 工作区保存原页的侧栏筛选、模式、顺序和分组设置 | 保留旧快照和当前页的有效值 | 恢复该页的输入与顺序，切页不覆盖其他页，不重新发起导航 |
| tab-layout | application-settings | repositories.pages.historyColumns, repositories.pages.filesColumns, repositories.pages.searchColumns, repositories.pages.blameColumns, repositories.pages.diffSplitPercent, repositories.pages.commitInfoHeight, repositories.pages.searchSplitPercent, repositories.pages.collaboration | 使用各标签类型的默认列布局和分隔尺寸 | 松手或恢复默认时写入工作区顶层，同类型跨仓库共用 | 保留上一份有效快照，报告已应用的布局，可重试保存 | 直接安装共享布局，旧工作区优先继承活动标签的自定义值 |
| task-lifetime | current-run | jobs, updates, diagnostics, commandSequences | 当前运行无旧任务；原execution/target/job代次/Binding限定寿命 | 不保存任务/取消意图为待执行动作；实际记录按原operation存储 | 保实际事实与原事务取消结算，不伪造业务成功 | 不恢复旧执行/PID/取消请求；独立读取按保存目标重新取得资源 |
| theme | application-settings, current-run | themes, themePreview, panels, settingsForm | defaults()原主题/主题编辑初值；草稿/预览/已应用调色板分离 | 原settings、主题目录文件及workspace编辑草稿/阅读；导出仅显式目标 | 保旧有效主题/设置与未提交草稿；已完成外部前缀如实报告 | 直接安装主题/草稿，Context只拿值副本；不apply/preview/save/import/export |
| undo | repository, page, file, current-run | repositories.undo, repositories.pages, commandSequences | 原真实逆向栈/端点；不从记录文字推导 | 原workspace/settings及paired snapshot的真实载荷和组合完成前缀 | 保真实已应用前缀与可恢复配对证据，明确失败，不吞入新草稿 | 独立安装栈/值与只读重建，不自动执行Undo/Redo或续组合 |
| update-restart | application-settings, current-run | updates, restart, panels, activity.updateAvailable, notifications | 原selfupdate状态机；自动检查开启；当前任务、候选与提醒记录默认为空 | 原事务journal与备份；按渠道和源保存最近检查、最后成功时间、远程可用版本和提醒去重；通知历史随workspace | 原事务按真实验证/回滚结算；检查失败保留远程候选并撤销旧本地候选，本地复核失败保留原事务；去重写入失败不发新提醒 | 直接恢复已观察版本和历史；无下载能力和待执行操作；调度和健康确认归启动生命周期 |
| version-files | page, current-run | versionFiles, repositories.pages | 原文件候选默认类型/空筛选，原版本目标与草稿分离 | 原workspace候选面板目标、筛选/布局及阅读；cache/任务不保存 | 保原应用候选/旧快照及未提交输入，原执行失败 | 直接装面板/目标，必要独立只读重建，不激活文件或续旧任务 |
| workspace | repository, page, file, current-run | repositories, activeRepository, activePage, panels | newPage/新仓库默认页与空集合；既有现场优先 | 原workspace v2/catalog/最近记录；草稿和阅读独立捕获 | 旧有效快照保留，原根实际前缀及失败可查询 | 独立快照安装后必要只读重建；不重放创建/关闭/切换/焦点 |

## 实际效果、任务与通知

按命令和完整名称核对发布权限。附带效果标出来源，带“提交后”的仅在主操作已有提交时允许。来自快速跳转的执行还可收起本次来源面板。只读查询没有业务回执或任务。`read` 可以丢弃取消后的读取结果，`transaction` 要等到验证或回滚完成。空的任务栏允许同步完成，不表示命令不需要窗口。

| 命令 | 直接效果 | 附带效果与来源 | 允许任务策略 |
| --- | --- | --- | --- |
| about.link | about.link.opened |  |  |
| activity.configure | titlebar.settings.saved |  |  |
| activity.panel | panel.changed | panel.closed（commands） |  |
| app.about | panel.opened, panel.refreshed |  |  |
| app.restart | app.restart.checkpoint.saved, app.restart.close.saved, app.restart.process.created, app.restart.quit.requested, app.restart.settings.saved, app.restart.workspace.released, app.restart.undo.cancel.requested |  | transaction |
| app.updates | panel.opened, panel.refreshed, panel.closed | panel.closed（settings，提交后）, panel.closed（activity，提交后）, titlebar.usage.saved（toolbar，提交后） |  |
| artifact.export | file.exported |  | read |
| artifact.open | page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| automation.configure | automation.configured |  |  |
| automation.context |  |  |  |
| automation.report | automation.report.show, automation.report.hide, automation.report.clear |  |  |
| automation.status |  |  |  |
| blame.columns | blame.columns.saved, reading.presentation.applied |  |  |
| blame.move | blame.selection.applied, reading.navigation.requested |  |  |
| blame.open | blame.line.selected, history.location.requested, history.location.applied, history.selection.applied, history.detail.ready, history.detail.failed, history.detail.content-failed, history.detail.paths.ready, history.detail.paths.failed, history.detail.paths.content-failed, history.detail.statistics.ready, history.detail.statistics.failed, history.detail.statistics.content-failed |  | read |
| blame.select | blame.selection.applied, reading.navigation.requested |  |  |
| catalog.activate | catalog.source.observed, repository.discovered, repository.activated, repository.installed, repository.worktree.applied, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（catalog）, task.cancel.requested（catalog）, version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后） | read |
| catalog.add | catalog.entry.registered, catalog.panel.changed, repository.validated, catalog.source.observed, repository.discovered, repository.activated, repository.installed, repository.worktree.applied, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（catalog）, task.cancel.requested（catalog）, version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后） | read |
| catalog.close | repository.closed, repository.activated | version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后） |  |
| catalog.draft | catalog.draft.applied |  |  |
| catalog.edit | catalog.entry.configured, catalog.order.applied, catalog.panel.changed, repository.validated, repository.reloaded, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后） | read |
| catalog.filter | catalog.panel.changed, catalog.sorted |  |  |
| catalog.open | panel.opened, panel.closed, catalog.panel.changed, task.cancel.requested | panel.closed（commands）, panel.closed（ssh）, panel.closed（navigator）, titlebar.usage.saved（toolbar，提交后） |  |
| catalog.profile.draft | profile.draft.applied |  |  |
| catalog.profile.select | catalog.panel.changed |  |  |
| catalog.remove | catalog.archived, repository.closed, repository.activated | version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后） |  |
| catalog.restore | catalog.restored |  |  |
| catalog.section | catalog.panel.changed |  |  |
| catalog.select | catalog.panel.changed |  |  |
| clipboard.copy | clipboard.written |  | read |
| code.search | page.created, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| collaboration.client | collaboration.applied |  |  |
| collaboration.draft | collaboration.applied, collaboration.draft.unsaved |  |  |
| collaboration.draft.discard | collaboration.applied |  |  |
| collaboration.grant | collaboration.applied |  |  |
| collaboration.management | collaboration.applied |  |  |
| collaboration.revoke | collaboration.applied |  |  |
| collaboration.view | collaboration.applied |  | read |
| commands.definition.archive | definition.archived |  |  |
| commands.definition.binding | definition.draft.applied |  |  |
| commands.definition.discard | definition.draft.discarded |  |  |
| commands.definition.draft | definition.draft.applied |  |  |
| commands.definition.edit | definition.draft.opened | panel.closed（commands） |  |
| commands.definition.editor | definition.editor.applied |  |  |
| commands.definition.input | definition.draft.applied |  |  |
| commands.definition.new | definition.draft.opened | panel.closed（commands） |  |
| commands.definition.save | definition.saved |  |  |
| commands.definition.step | definition.draft.applied |  |  |
| commands.definition.validate |  |  |  |
| commands.form | command.form.applied |  |  |
| commands.library.filter | command.library.filtered |  |  |
| commands.library.open | panel.opened | panel.closed（commands） |  |
| commands.library.select | command.library.selected |  |  |
| commands.open | command.form.applied, panel.focus.deferred, panel.task.cancel.requested, panel.opened, panel.refreshed, panel.closed | titlebar.usage.saved（toolbar，提交后） |  |
| commands.output | command.output.applied |  |  |
| commands.sequence.cancel | sequence.cancel.requested |  |  |
| commands.sequence.result |  |  |  |
| comment.edit | collaboration.applied |  |  |
| comment.locate | page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| comment.reply | collaboration.applied |  |  |
| comment.restore | collaboration.applied |  |  |
| comment.retract | collaboration.applied |  |  |
| comparison.configure | reading.configuration.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| comparison.inspect | reading.configuration.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| comparison.pin | page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| comparison.swap | reading.configuration.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| connection.configure | connection.configured, catalog.panel.changed, connection.probed |  | read |
| connection.probe | connection.probed |  | read |
| connection.remove | connection.removed, catalog.panel.changed |  |  |
| content.find | reader.changed |  |  |
| content.find.close | reader.changed |  |  |
| content.find.move | reader.changed |  |  |
| content.goto | reader.changed |  |  |
| content.goto.apply | reader.changed |  |  |
| content.goto.close | reader.changed |  |  |
| detail.mode | reading.applied, reading.failed, reading.requested |  | read |
| diagnostics.cancel | task.cancel.requested |  |  |
| diagnostics.clean | log.file.removed, log.file.rewritten, log.memory.cleared, log.snapshot.loaded, log.snapshot.partial |  | read |
| diagnostics.close | log.console.closed, task.cancel.requested |  |  |
| diagnostics.copy | clipboard.written |  |  |
| diagnostics.detail.close | log.detail.closed |  |  |
| diagnostics.export | file.exported |  | read |
| diagnostics.filter | log.filters.applied |  |  |
| diagnostics.filters.clear | log.filters.applied |  |  |
| diagnostics.find | reader.changed |  |  |
| diagnostics.find.close | reader.changed |  |  |
| diagnostics.find.move | reader.changed |  |  |
| diagnostics.follow | log.follow.applied |  |  |
| diagnostics.open | log.console.opened, log.console.refreshed, log.snapshot.loaded, log.snapshot.partial | panel.closed（commands）, panel.closed（activity）, panel.closed（operations）, panel.closed（settings）, titlebar.usage.saved（toolbar，提交后） | read |
| diagnostics.operations | panel.task.cancel.requested, panel.opened, panel.refreshed, panel.closed |  |  |
| diagnostics.refresh | log.snapshot.loaded, log.snapshot.partial |  | read |
| diagnostics.section | log.section.applied |  |  |
| diagnostics.select | log.record.selected |  |  |
| diagnostics.settings | panel.task.cancel.requested, panel.opened, panel.refreshed, panel.closed |  |  |
| diagnostics.task | log.task.applied |  |  |
| diagnostics.wrap | log.wrap.applied |  |  |
| diff.context | reading.diff.applied |  |  |
| diff.expand | reading.diff.applied |  |  |
| diff.navigate | reading.navigation.requested |  |  |
| editor.configure | reading.presentation.applied |  |  |
| execution.configure | execution.configured, catalog.panel.changed, execution.probed |  | read |
| execution.remove | execution.removed, catalog.panel.changed |  |  |
| favorite.move | favorite.applied |  |  |
| favorite.set | favorite.applied |  |  |
| file.blame | page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（activity，提交后） | read |
| file.history | page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（activity，提交后） | read |
| file.history.configure | reading.options.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| file.load | page.body.ready, page.body.failed, page.body.content-failed |  | read |
| file.select | file.selected |  | read |
| file.side | reading.applied, reading.failed, reading.requested |  | read |
| file.view | reading.presentation.applied |  |  |
| files.columns | files.columns.saved, reading.presentation.applied |  |  |
| files.filter | files.filter.applied |  |  |
| files.layout | files.view.applied |  | read |
| files.scope | files.filter.applied, files.view.applied |  | read |
| files.sort | files.view.applied |  |  |
| git.configure | catalog.execution.synced, git.configured, git.probed |  | read |
| git.probe | git.probed |  | read |
| history.background | reading.presentation.applied |  |  |
| history.columns | history.columns.saved, reading.presentation.applied |  |  |
| history.condition.remove | history.scope.applied, reading.configuration.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| history.filter.add | history.inputs.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| history.filters.clear | history.inputs.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| history.find | reading.presentation.applied |  |  |
| history.fold | history.graph.applied |  |  |
| history.graph.spacing | settings.graph.spacing.saved |  |  |
| history.latest | history.location.requested, history.location.applied, history.selection.applied, history.detail.ready, history.detail.failed, history.detail.content-failed, history.detail.paths.ready, history.detail.paths.failed, history.detail.paths.content-failed, history.detail.statistics.ready, history.detail.statistics.failed, history.detail.statistics.content-failed |  | read |
| history.load | page.body.ready, page.body.failed, page.body.content-failed |  | read |
| history.locate | history.location.requested, history.location.applied, history.selection.applied, history.detail.ready, history.detail.failed, history.detail.content-failed, history.detail.paths.ready, history.detail.paths.failed, history.detail.paths.content-failed, history.detail.statistics.ready, history.detail.statistics.failed, history.detail.statistics.content-failed | panel.closed（activity，提交后） | read |
| history.main | page.activated |  |  |
| history.order | reading.configuration.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| history.redo | redo.applied, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| history.related.open | history.references.empty, page.created, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| history.scope | history.scope.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| history.search | history.inputs.applied, page.created, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed, history.location.requested, history.location.applied, history.selection.applied, history.detail.ready, history.detail.failed, history.detail.content-failed, history.detail.paths.ready, history.detail.paths.failed, history.detail.paths.content-failed, history.detail.statistics.ready, history.detail.statistics.failed, history.detail.statistics.content-failed |  | read |
| history.select | history.selection.applied, history.detail.ready, history.detail.failed, history.detail.content-failed, history.detail.paths.ready, history.detail.paths.failed, history.detail.paths.content-failed, history.detail.statistics.ready, history.detail.statistics.failed, history.detail.statistics.content-failed |  | read |
| history.undo | undo.applied, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| identity.search | history.inputs.applied, page.created, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| image.zoom | reading.presentation.applied |  |  |
| interface.zoom | settings.interface.zoom.saved |  |  |
| layout.detail | reading.presentation.applied |  |  |
| layout.panel | reading.presentation.applied |  |  |
| layout.reset | reading.presentation.applied |  |  |
| layout.resize | reading.presentation.applied |  |  |
| markdown.diagram | reading.presentation.applied |  |  |
| markdown.toc | reading.presentation.applied, reading.navigation.requested |  |  |
| message.open | message.opened | panel.closed（commands）, panel.closed（command-library） | read |
| navigation.back | navigation.applied, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| navigation.files.activate | page.activated, page.rebuilt, version-files.activated, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（commands） | read |
| navigation.files.cancel | task.cancel.requested, version-files.changed |  |  |
| navigation.files.close | task.cancel.requested, version-files.changed |  |  |
| navigation.files.configure | task.cancel.requested, version-files.changed |  |  |
| navigation.files.filter | version-files.changed |  |  |
| navigation.files.load | version-files.loaded, version-files.read.requested |  | read |
| navigation.files.open | version-files.changed, task.cancel.requested | panel.closed（navigator）, panel.closed（commands） |  |
| navigation.files.select | version-files.changed |  |  |
| navigation.forward | navigation.applied, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| navigation.input | navigator.input.applied |  |  |
| navigation.open | panel.opened, navigator.focus.requested | panel.closed（commands）, panel.closed（command-library） |  |
| navigation.recent.open | page.activated, page.rebuilt, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（activity，提交后） | read |
| navigation.select | navigator.selection.applied |  |  |
| notification.history | panel.notification.read, panel.notification.cleared |  |  |
| operations.clear | operations.history.cleared |  |  |
| operations.diagnostics | operations.diagnostics.opened, log.snapshot.loaded, log.snapshot.partial | panel.closed（commands）, panel.closed（activity）, panel.closed（operations） | read |
| operations.filter | operations.view.applied |  |  |
| operations.open | panel.opened, panel.refreshed, panel.closed | titlebar.usage.saved（toolbar，提交后） |  |
| operations.receipts |  |  |  |
| operations.select | operations.view.applied |  |  |
| page.activate | page.activated | panel.closed（activity，提交后） | read |
| page.cancel | task.cancel.requested |  |  |
| page.close | page.closed |  |  |
| page.query.retry | search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| page.refresh | page.refresh.deferred, repository.installed, repository.refreshed, ssh.connection.saved, tag.loaded, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| page.top | reading.presentation.applied |  |  |
| panel.close | panel.closed, log.console.closed, task.cancel.requested |  |  |
| reader.control | reader.changed |  |  |
| repo.activate | repository.activated | version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后）, panel.closed（activity，提交后） | read |
| repo.browse | repository.browse.opened, repository.browse.changed, repository.browse.loaded, repository.browse.visited, catalog.draft.applied, panel.closed |  | read |
| repo.close | repository.closed | version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后） |  |
| repo.draft | repository.draft.applied |  |  |
| repo.open | repository.activated, repository.installed, repository.worktree.applied, ssh.connection.saved, repository.browse.opened, repository.browse.loaded, repository.browse.visited, repository.browse.changed, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（commands）, panel.closed（ssh）, panel.closed（repository-browser）, version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后）, panel.closed（activity，提交后） | read |
| repo.source.configure | catalog.panel.changed, catalog.source.bound, repository.closed, repository.reconfigured, repository.reloaded, repository.validated, repository.worktree.applied, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后） | read |
| repo.source.select | catalog.panel.changed, catalog.source.bound, repository.closed, repository.reconfigured, repository.reloaded, repository.validated, repository.worktree.applied, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后） | read |
| repo.ssh.dialog | panel.opened, panel.refreshed, panel.closed | titlebar.usage.saved（toolbar，提交后） |  |
| repo.ssh.help | ssh.help.opened |  |  |
| repo.ssh.open | repository.activated, repository.installed, repository.worktree.applied, ssh.connection.saved, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（ssh）, panel.closed（commands）, panel.closed（repository-browser）, version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后） | read |
| repo.ssh.probe | ssh.probed |  | read |
| results.export | file.exported |  | read |
| results.open | page.created, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| search.columns | search.columns.saved, reading.presentation.applied |  |  |
| search.input | reading.presentation.applied, reading.navigation.requested |  |  |
| search.navigate | search.context.target.applied, search.selection.applied, page.body.ready, page.body.failed, page.body.content-failed, history.selection.applied, history.detail.ready, history.detail.failed, history.detail.content-failed, history.detail.paths.ready, history.detail.paths.failed, history.detail.paths.content-failed, history.detail.statistics.ready, history.detail.statistics.failed, history.detail.statistics.content-failed |  | read |
| search.open | message.opened, page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（commands） | read |
| search.record.manage | search.record.applied |  |  |
| search.replay | page.created, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（search-records，提交后） | read |
| search.select | search.context.target.applied, search.selection.applied, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| settings.apply | settings.applied, settings.closed, git.probed, catalog.execution.synced |  | read |
| settings.edit | settings.category.applied, settings.draft.applied, settings.reveal.applied, settings.search.applied |  |  |
| settings.open | panel.opened, panel.refreshed, panel.closed | titlebar.usage.saved（toolbar，提交后） |  |
| sidebar.configure | sidebar.preferences.applied |  |  |
| sidebar.navigate | sidebar.cursor.applied, sidebar.expansion.applied, page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed, tag.page.created, tag.page.activated, tag.page.reused, tag.loaded, history.location.requested, history.location.applied, history.selection.applied, history.detail.ready, history.detail.failed, history.detail.content-failed, history.detail.paths.ready, history.detail.paths.failed, history.detail.paths.content-failed, history.detail.statistics.ready, history.detail.statistics.failed, history.detail.statistics.content-failed | panel.closed（activity，提交后） | read |
| stash.open | page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| submodule.open | page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| tag.open | tag.page.created, tag.page.activated, tag.page.reused, tag.loaded, page.body.failed | panel.closed（activity，提交后） | read |
| task.cancel | task.cancel.requested |  |  |
| theme.apply | theme.state.applied |  |  |
| theme.cancel | theme.state.applied |  |  |
| theme.delete | theme.state.applied |  |  |
| theme.draft | theme.draft.applied |  |  |
| theme.duplicate | theme.state.applied |  |  |
| theme.edit | theme.state.applied |  |  |
| theme.editor | theme.state.applied |  |  |
| theme.export | file.exported |  | read |
| theme.filter | theme.state.applied |  |  |
| theme.group | theme.state.applied |  |  |
| theme.import | theme.imported |  | read |
| theme.preview | theme.state.applied |  |  |
| theme.reset | theme.state.applied |  |  |
| theme.role.move | theme.state.applied |  |  |
| theme.role.select | theme.state.applied |  |  |
| theme.save | theme.state.applied |  |  |
| theme.select | theme.state.applied |  |  |
| thread.create | collaboration.applied |  | read |
| thread.delete | collaboration.applied |  | read |
| thread.get |  |  |  |
| thread.list |  |  |  |
| thread.reopen | collaboration.applied |  |  |
| thread.resolve | collaboration.applied |  |  |
| todo.archive | collaboration.applied |  |  |
| todo.create | collaboration.applied |  |  |
| todo.create-from-thread | collaboration.applied |  |  |
| todo.get |  |  |  |
| todo.item.open | page.created, page.activated |  | read |
| todo.list |  |  |  |
| todo.open | page.created, page.activated |  |  |
| todo.restore | collaboration.applied |  |  |
| todo.status | collaboration.applied |  |  |
| todo.update | collaboration.applied |  |  |
| toolbar.configure | titlebar.settings.saved |  |  |
| tree.expand | directory.expansion.applied, directory.metadata.failed, directory.metadata.loaded, sidebar.cursor.applied, sidebar.expansion.applied |  | read |
| tree.retry | directory.metadata.loaded, directory.metadata.failed, directory.retry.requested |  | read |
| ui.commands |  |  |  |
| ui.focus | focus.requested | panel.closed（commands） |  |
| ui.mark.clear | automation.marks.changed |  |  |
| ui.mark.set | automation.marks.changed |  |  |
| ui.result |  |  |  |
| ui.show | page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed | panel.closed（commands） | read |
| ui.state |  |  |  |
| updates.cancel | task.cancel.requested |  |  |
| updates.check | update.checked, update.offer.invalidated |  | read |
| updates.install | update.application.restored, update.application.verified, update.checkpoint.saved, update.offer.invalidated, update.previous.verified, update.snapshot.captured, update.transaction.prepared, update.transaction.settled, update.transaction.started, update.transaction.unsaved |  | transaction |
| updates.recovery.reveal | update.recovery.reveal.accepted, update.recovery.reveal.started |  | transaction |
| workspace.open | page.activated, page.created, page.body.ready, page.body.failed, page.body.content-failed |  | read |
| worktree.activate | repository.worktree.applied, page.restored, search.context.target.applied, page.body.ready, page.body.failed, page.body.content-failed | version-files.context.invalidated（version-files，提交后）, task.cancel.requested（version-files，提交后）, panel.closed（activity，提交后） | read |

### 结果类型与生命周期

| 结果类型 | 任务归属与取消 | 结果通知 |
| --- | --- | --- |
| auxiliary | 原执行的明确文件/领域读取；快照与派生读取另属所属生命周期 | 实际receipt和原根终态；失败/取消/已完成前缀分开 |
| cancel | 只取消原任务/代次；读取封闭，事务等待实际结果；不创建无关任务 | 取消请求与被取消原根终态分开，保真实已完成前缀 |
| catalog | 原Store/来源/目标与冻结Binding；只原必需任务或明确事务结算 | 实际保存、读取、取消/部分完成与终态逐步归原根 |
| collaboration | atomic local store; cancellable anchor navigation and derived Git branch reads | durable revision and explicit target |
| command-definitions | Source编辑同步；执行仅原编译计划/子根/任务，恢复不执行 | 实际Source接受/保存/组合前缀及终态；原生InputVersion只组件确认 |
| execution-configuration | 原执行配置意图/设置scene与冻结探测资源；成功后同步真实catalog默认项 | git/ssh实际探测、settings已保存和catalog同步分步事实；失败保真实前缀 |
| external-output | 原冻结载荷/目标/Binding及受限handoff；取消/失败结算原资源 | 以实际外部交接完成为准；部分/失败不冒充成功，不要求Undo |
| log-console | 原store/run/console intent与任务；恢复独立，迟到拒绝 | 只实际console结果与外部交接；失败/取消/PID释放归原任务 |
| observation | none:observation | 独立只读Data/查询错误；不生成业务成功收据 |
| preferences | 同步准备/保存/实际发布；不自动启动Git读取 | 保存失败与实际应用前缀按原根通知；无变化不伪造变化 |
| reader | 只操作已加载原文档；派生渲染归文件/页面生命周期，不建资源命令根 | 原文档/参数/内容版本核对后实际发布，拒绝旧候选/原生确认 |
| reading | 原execution+原parent+原target/version/job.seq+冻结Binding；必需读取取消封闭原根 | 具体结果沿原任务发布；失败/迟到不改替换目标，快照安装无根 |
| repository | 原执行/页面/来源/版本和冻结Binding；独立恢复另有端口 | 原根收据及实际终态；已重建/已关闭前缀如实保留 |
| selection | 原执行/目标的明确读取或精确同根复用；晚到及取消失效 | 选择实际前缀与后续读取成功/失败分别通知，不把调用或UI摘要当成功 |
| theme | 文件对话框/IO明确原执行归属；取消不apply草稿 | 真实保存/导入/预览事实及原根终态；附带关闭同根 |
| undo | 固定原Store/栈端点/载荷/Binding；读取成功后移栈，事务取消守原屏障 | 原逆向根/子步骤的实际效果，失败/取消/保存前缀与终态明确 |
| update-restart | 原update/restart意图/代次；事务取消等待实际验证/回滚/退出释放 | 退出换包以 staged 记录交接，以新版实际校验和会话恢复确认健康。框架重启只记录请求，普通重启记录实际创建的进程 |

用户预设和组合命令使用 `user-sequence-plan`、`command-definitions` 与 `compiled-sequence`。组合执行协调已经编译的计划，各步骤遵循自己的合同，保留实际完成的进度。源文本、已保存定义、运行计划和原生输入状态相互独立。恢复时不继续执行组合。
