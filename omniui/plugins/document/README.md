# 单文件文稿

`github.com/herlanai/omnigo/omniui/plugins/document` 管理一个磁盘文件及其编辑状态。内容用不可变 Go 字符串保存，原文件的字节会完整保留，包括换行及非 UTF-8 数据。应用负责内容解码、窗口、菜单、文件选择和关闭提示。

```go
doc, err := document.Open(path)
if err != nil {
    return err
}
if err := doc.Set(editedText); err != nil {
    return err
}
if err := doc.Save(); err != nil {
    return err
}
state, text := doc.Snapshot()
```

`Set`、`State`、`Content` 和 `Snapshot` 可以在其他 goroutine 保存时调用。磁盘操作彼此串行，均为同步调用，桌面窗口应使用应用自己的 worker 或 `env.RunTask`，在 UI 回调中读取最新状态。不要把可变 UI 对象交给 worker。保存期间继续输入时，保存开始时的版本写入文件，之后的输入仍显示为未保存。内容回到磁盘版本会清除 `Dirty`，`Revision` 继续递增。

## 保存和冲突

- `New("")` 创建空白文稿，`New(content)` 的非空内容会标记为待保存。无路径时 `Save` 返回 `ErrPathRequired`。应用选择新位置后调用 `SaveAs(path)`。目标已存在会返回可用 `errors.Is(err, fs.ErrExist)` 识别的错误。用户明确确认覆盖后才适合调用 `SaveAsReplacing(path)`。
- 监听器通知、窗口重新获得焦点或定时检查时，可在 worker 调用 `Poll()`。它读取整个文件，比较文件身份和内容，能识别大小与时间戳相同的变化。未修改的文稿跟随磁盘内容更新。有待保存内容且两边不一致时返回 `ErrConflict`，保留内存版本。外部删除会设置 `Deleted` 并返回 `ErrConflict`。
- `Save()` 自行检查磁盘版本。解决冲突时可以用 `SaveAs` 写入新文件，用 `Revert` 放弃本地编辑，或在确认后用 `SaveAnyway` 写回原路径。后者也能重建已删除的文件。
- 写入先在目标目录创建临时文件，完成写入和文件同步后再发布。新文件通过硬链接发布，文件系统不支持时返回错误。替换现有文件通过 `os.Rename`，原子性取决于系统和文件系统。保留基本权限位，拒绝最终路径为符号链接或已有文件没有写权限位的情况。没有跨进程锁，检查与发布之间仍可能有其他写入。未同步父目录，也未保留扩展属性、ACL、原所有者或硬链接关系。

## 恢复和关闭

- 应用为每个文稿分配独立的私有恢复路径。可以在输入停顿后调用 `WriteRecovery(path)`，写入带版本和损坏校验的完整快照。内容未加密。恢复副本的发现、保留和清理由应用管理。
- `Recover(path)` 返回待保存、未绑定的文稿。原路径仅为 `State().RecoveredFrom` 提示，恢复后不会直接覆盖原文件。
- `Close(CloseIfClean)` 在尚有编辑时返回 `ErrDirty`，文件已删除时返回 `ErrConflict`。应用可以提示用户并调用 `Close(SaveAndClose)` 或 `Close(DiscardAndClose)`。保存失败或在保存时又产生修改，文稿保持打开。取消关闭时保持现有对象即可。
- 当前没有自动轮询、后台保存计时器、跟踪外部改名、系统最近文件、原生标题栏标记或退出恢复 UI。大文件读写和恢复备份都需要完整内容，不能作为增量存储。
