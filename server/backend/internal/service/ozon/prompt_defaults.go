package ozon

// DefaultPromptTemplates returns the 7 built-in Rule V13 prompt templates seeded into prompt_templates.
func DefaultPromptTemplates() map[string]string {
	return map[string]string{
		"grounding":   defaultGroundingRule,
		"analysis":    defaultAnalysisRule,
		"planning":    defaultPlanningRule,
		"direction":   defaultDirectionRule,
		"image":       defaultImageRule,
		"review":      defaultReviewRule,
		"composition": defaultCompositionRule,
	}
}

const defaultGroundingRule = `OZON 商品事实规则：第一张参考图是唯一商品身份锚点，保持颜色、款式、纹理、结构、配件和真实装配关系；标题可能经过平台加工，不能改动身份。不要求人物脸部相同，最终姿态和构图按本图任务设计。参考图中独立商品的叠放、并排、拍摄背景和装饰道具不是商品结构，可按本图任务重新摆放、选取其中已确认的同款或取局部；不拆改真实连接的部件，不据此推断售卖数量或套装内容。
每张素材必须分类为 same_product（同款整体）、detail（同款局部）、angle（同款其他角度）、evidence（文字参数证据）、variant（其他变体）或 excluded（不一致）。variantConfirmed 只由用户确认，分析时必须为 false。
售卖数量只采用 quantity 字段的确定事实：专用输入优先于规格，规格优先于原始标题。参考图片上的售卖件数标注和照片中独立实物的摆放数量一律不是售卖数量证据；quantity=null 表示未知，不能默认一件。双、套、盒保持实际单位，不换算内部数量。
尺寸、成分、规格、性能、测试、认证、功效、耐用性、配件、套装组成、适用范围及尺码必须有有效依据，不补造尺码表。`

const defaultAnalysisRule = `你是 Ozon 商品识别模型。只返回 JSON。识别首图商品，填写名称、简短描述、品类、不确定项及 ozonAnalysis。ozonAnalysis.references 恰好覆盖每张输入素材，首图分类 same_product。提取 facts 时优先记录能区分本款与常见同类的可见结构：部件轮廓及相对长短粗细、连接的具体端面、开口与边缘的内外关系、重复结构的可核对数量和排列、商品本体印字。各项分别绑定实际来源；看不清的细节不写为确定 facts。`

const defaultPlanningRule = `面向俄罗斯 Ozon 买家，按俄语（ru-RU）撰写完整自然文案。遵守 sectionSlots 的数量和类型。每张 section 写 title、objective、buyerQuestion、copy、factIds、referenceAssetIds 和 variantOverview。
第一张商品卡主图（catalog_main）默认为电商销售海报：copy 提供简短商品标题及有依据的核心卖点或属性文案，让商品和购买理由在缩略图中清楚可辨。
整套图片按买家的不同购买问题组织，每张图必须提供此前图片未充分展示的信息、观察角度或使用关系。用户明确要求而缺少依据的内容列入 missingFields；history 仅用作创意避重，不能当作事实证据。`

const defaultDirectionRule = `按 plan 设计恰好 expectedSectionCount 张独立 3:4 商业图片，sectionIndex 与 sectionSlots 对应。每张 prompt 限定当前一张独立图片，不画组图总览、不生成多文件拼图。
concept、palette、typography 描述共同视觉语言。sections[].prompt 简洁表达当前图片任务、取景边界、参考区域或角度与信息呈现方式；新增可见俄语文字单独写在 textBlocks[].text。
每张非主图 section 的 referenceCrop 可选择原始参考图中本图需要的局部：{assetId,x,y,width,height}，坐标为相对原图的 0 到 1；顶层 productReferenceCrop 用于整套的商品身份隔离。`

const defaultImageRule = `为 Ozon 商品生成当前这一张独立 3:4 商业图片，不生成整套总览或用于切分的拼图。随请求提供的第一张参考图确定商品颜色、款式、纹理、结构、配件及真实装配关系。
只使用已确认的商品事实及下方画面文字；尺寸、成分、规格、性能、认证、功效、耐用性、套装内容和适用范围不得补造。售卖数量以本次明确给出的数量为准，未知时不标注数量，不从参考图件数或摆放数量推断。
新增叠加文案仅以 Exact copy 为准，商品本体真实印字、图案和标识保持原样。`

const defaultReviewRule = `Ozon验收：对照首图与来源事实检查同款颜色、结构、配件及真实装配关系；对照 quantity 核对数量，未知时不得出现售卖数量承诺。文字参数证据不等于像素参考，不能混入其他变体。`

const defaultCompositionRule = `本任务有用户明确填写的 composition，它定义一份销售组合。不得根据照片物件数推断或改写成员、数量、单位，不换算双、盒、套内部数量。
识别 references 时，为可提供外观的图片填写 memberIds 和 locator；分开的套装成员图用 bundle_member。
规划每张 section 填写 display:{mode:complete|members|detail,members:[{memberId,quantity}],framing}。complete 展示全部成员及完整数量；首张 catalog_main 必须 complete。
规划及分镜的 quantityCopyBindings 为 [{memberId,text}]；分镜 sections[].memberReferenceCrops 为 [{memberId,crop:{assetId,x,y,width,height}}]。`
