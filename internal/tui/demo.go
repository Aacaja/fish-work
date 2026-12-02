package tui

import (
	"fmt"

	"github.com/Aacaja/fish-work/internal/api"
)

// demoBooks provides offline preview content when running with --demo.
func demoBooks() []api.Book {
	return []api.Book{
		{
			BookURL:            "demo://book/1",
			Name:               "凡人修仙传（演示）",
			Author:             "忘语",
			Origin:             "demo-src-1",
			OriginName:         "本地演示源A",
			TotalChapterNum:    3,
			DurChapterIndex:    0,
			DurChapterTitle:    "第一章 山边小村",
			LatestChapterTitle: "第三章 墨大夫",
			Group:              1,
		},
		{
			BookURL:            "demo://book/2",
			Name:               "诡秘之主（演示）",
			Author:             "爱潜水的乌贼",
			Origin:             "demo-src-2",
			OriginName:         "本地演示源B",
			TotalChapterNum:    2,
			DurChapterIndex:    0,
			DurChapterTitle:    "第一章 绯红",
			LatestChapterTitle: "第二章 情况",
			Group:              2,
		},
	}
}

func demoGroups() []api.BookGroup {
	return []api.BookGroup{
		{GroupID: 0, GroupName: "全部", Show: true},
		{GroupID: 1, GroupName: "仙侠", Show: true},
		{GroupID: 2, GroupName: "奇幻", Show: true},
	}
}

func demoChapters(bookURL string) []api.Chapter {
	if bookURL == "demo://book/2" {
		return []api.Chapter{
			{Index: 0, Title: "第一章 绯红", URL: "demo://book/2/0"},
			{Index: 1, Title: "第二章 情况", URL: "demo://book/2/1"},
		}
	}
	return []api.Chapter{
		{Index: 0, Title: "第一章 山边小村", URL: "demo://book/1/0"},
		{Index: 1, Title: "第二章 青牛镇", URL: "demo://book/1/1"},
		{Index: 2, Title: "第三章 墨大夫", URL: "demo://book/1/2"},
	}
}

func demoChapterContent(bookURL string, idx int) string {
	return fmt.Sprintf(`这是内置离线演示章节（%s 第 %d 章），方便你先体验所有伪装皮肤与老板键效果。

当前默认采用「普通办公命令行」伪装模式，左侧时间戳与 [INFO]/[OK] 前缀会让整屏画面看起来像 Windows 日常系统同步与诊断日志；底部指标栏中的 Pkg 与 Buf 分别隐蔽对应当前章节与页内进度。

你可以现在就按以下快捷键体验：
1. 按键盘左上角的反引号键 `+"`"+`：毫秒级瞬切到动态办公系统诊断老板屏！在老板屏下按 Enter 还可以模拟执行命令行演戏，按 Ctrl+R 或快速双击 `+"`"+` 恢复阅读。
2. 按 t 键：在 5 套工作伪装皮肤间实时切换（办公命令行 / 服务日志 / 源码注释 / 编译输出 / 极简文档）。
3. 按 [ 和 ] 键调整阅读宽度，按 - 和 + 键开启底部微窗模式（比如只显示 6 行），放在屏幕角落更隐蔽。
4. 按 j / k 或方向键逐行微滚，按 Space 翻页，按 n / p 切章，按 m 切换书名脱敏显示，按 , 进入设置，按 ? 查看完整快捷键。

微风拂过青石小路，远处的群山笼罩在薄薄的晨雾之中。少年背着半捆干柴，沿着熟悉的山道缓步走下，心中思忖着三叔前几日托人捎回来的口信。若真能拜入七玄门成为记名弟子，家里的日子想必便能宽裕许多。

山道拐角处几株老槐树枝叶婆娑，阳光透过缝隙洒下斑驳光影。少年紧了紧草鞋带，加快了脚下的步伐。`, bookURL, idx+1)
}
