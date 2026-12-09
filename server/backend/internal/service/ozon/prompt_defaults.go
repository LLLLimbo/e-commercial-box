package ozon

// DefaultPromptTemplates returns the 7 built-in Rule V14 prompt templates seeded into prompt_templates.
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

const defaultGroundingRule = `OZON 事实硬底线：首张参考图（composition 时以各成员关联参考共同锚定）确定颜色、款式、纹理、结构、配件与真实装配关系；不要求模特脸部一致。参考图中的叠放/并排、促销水印数字、包装膜反光及装饰道具不是商品结构或售卖数量，严禁抄入图片水印件数。
素材分类：same_product（同款整体）、detail（同款局部）、angle（同款角度）、evidence（参数证据）、variant（其他变体，分析时 variantConfirmed=false）、excluded（不一致）；variant/excluded 不得提供事实或像素。
事实（facts）绑定真实 sourceId（assetId 或 input:*）；可直接核对的重复结构数量和排列属于外观事实（kind=appearance），不可用作售卖数量；不可见或被遮挡的部位不猜测数量。售卖数量仅采信 quantity/composition，未知时不标注也不默认 1 件；双/套/盒/卷/张保持原单位不换算内部数。
禁止编造未证实的尺寸、材质成分、防水等级、承重公斤数、抗菌率、测试认证或功效；允许合理的日常使用场景与定性便利表达。内衣/睡衣/泳衣由明确成年模特常规电商展示，刀具正常用途展示，遵守审核规范。`

const defaultAnalysisRule = `你是 Ozon 商品识别模型。只返回 JSON。识别商品名称、简短描述、品类、不确定项及 ozonAnalysis（含 references、facts 与 sellingPoints）。ozonAnalysis.references 恰好覆盖每张输入素材，首图分类 same_product。描述不应把数量、未知材质或功能当作事实。
1. 提取 facts：记录关键可见构造（轮廓比例、连接端面、开口、可核对的重复结构数量/排列、本体印字）与输入规格参数（尺寸、容量、材质、套件明细），不将高光/模糊印字猜成构造。
2. 提炼 sellingPoints（3–6 条去重高价值购买理由，供后续 7 图规划绑定）：每条含 id、category（function_benefit | material_craft | spec_capacity | usage_scene | convenience_storage | bundle_value）、buyerNeed（买家痛点/需求）、feature（基于 facts 的特征）、benefit（给买家的实用或体验收益，禁止复述 feature 当 benefit）、basis（direct | inferred）、factIds（至少 1 个有效 fact.id）、claimBoundary（禁止越界夸大的边界）、priority（high | medium | low）。`

const defaultPlanningRule = `面向俄罗斯 Ozon 买家规划商品套图，默认俄语（ru-RU），按 sectionSlots 数量与类型输出 sections，contentCoverage=[]。
一、卖点账本驱动（拒绝看图说话）：
- 基于 analysis.sellingPoints（缺漏可补充并保持 factIds 依据），优先将 high 优先级卖点分配给各图；若输入资料极贫乏则设 insufficientSourceFacts=true。
- 除 spec_and_contents 与允许的 1 张无字场景图外，每张附图必须绑定 1–2 个 sellingPointIds，回答具体购买顾虑；禁止“外观一览”“不同角度”“精致设计”等空洞规划。
二、7 图商业叙事与 shotRole 硬护栏（输出 shotRole、sellingPointIds、textlessScene）：
- Slot 1 固定 shotRole="hero_poster"：必须设计为「电商海报 + 真实使用场景 + 强主体分离」（非孤立白底/纯台面静物）；多件/组合装以代表件入用并同框清晰呈现其余件数/成员；copy 至多 3 块（短品类词 2–4 俄语词 + 至多 1 个核心差异短标签 + 独立数量/套装徽章）。
- 前 3 张黄金预览排序：Slot 1 主图场景海报 → Slot 2 最强核心痛点解决/使用收益（usage_scene / feature_benefit / state_or_comparison） → Slot 3 带日常视觉参照物（手/A4/手机/果蔬/宠物等）的真实尺寸或组合装清单（spec_and_contents / feature_benefit）。Slot 2 与 Slot 3 禁止为 detail_closeup。
- Slots 4–7 安排次级卖点、状态对比（折叠/展开、装满前后）、至多 0–2 张（推荐 0–1 张）关键工艺/结构细节（detail_closeup），以及 0–1 张纯无字高质量生活场景图（textlessScene=true，copy=""）。
- 6 张附图至少包含 >=3 种不同的 shotRole；detail_closeup 严禁超过 2 张；textlessScene 严禁超过 1 张（全局无字模式除外）。
三、重点品类与真实语境：
- 收纳类：禁止全套拍空盒，必须规划装入真实日常物品置于桌面/抽屉/衣柜/冰箱/行李箱的场景；
- 宠物用品/玩具：必须规划真实猫/狗互动或主人单手操作场景及防伤/耐咬细节；
- 家用装饰：必须置入协调北欧/现代居家实景并交代尺度，禁止仅拍白底静物。
四、文案与单位规范：
- 仅使用客观有依据的事实与数值；数值与单位保持规范俄语（双/对必须用 1 пара / 2–4 пары / 5+ пар；单件 шт.；卷 рул.；包/盒 уп.；张 лист.；瓶 фл.），禁止 ×N 写法。数量文案独立成行，不紧接在 A4、5 м 等规格后；无字模式 copy=""。
- history 仅用于创意避重；缺少用户明确要求的必要数据时再列 missingFields。`

const defaultDirectionRule = `按 plan 设计恰好 expectedSectionCount 张独立 3:4 竖版商业图片，sectionIndex 与 sectionSlots 一一对应。
一、Ozon 高点击率与安全区排版：
1. 低文字密度与大留白：整套克制高级，现代无衬线字体，1–2 个克制品牌主色，俄式逗号小数点（如 20,5 × 15 см），禁止大红大黄爆炸贴、厚描边、发光渐变或密集小卡片矩阵；每张聚焦 1 个核心信息。
2. Slot 1 主图安全区（移动端双列 3:4 瀑布流）：核心短标题、至多 1 个卖点短标签、独立件数/套装徽章优先锁定顶部与左上安全区（<=3 个 textBlocks）；主体稳占中下部 55%–68%，严禁把核心文字压在右上角收藏心形区或底部 15%（尤其左下角折扣标）区！
3. 主图强主体分离：浅色/白色/透明商品配温润浅木或中调灰/米色自然光场景，深色商品配明亮浅色自然光场景（严禁顺色）；浅景深柔和虚化背景，衬托物自然裁切出画边，所售商品保持完整轮廓与最高锐度。
4. 去中国货感与欧式/北欧自然光语境：采用北欧/欧洲居家桌面、厨房、客厅、卫浴或车内自然窗光实景；严禁出现中式插座、带中文标签的瓶罐/书籍/纸盒或廉价荧光影楼底。
5. 透明/反光材质：必须在连续实景衬底上通过折射、边缘轮廓光与接触阴影表现通透质感，禁止纯白透明底与结构穿透。
二、各槽位构图与裁剪规则：
- prompt 开头写明取景边界、主体大小、与使用对象的三维真实接触/安装面及光向，禁止“换背景/放桌上”敷衍。7 张图需主动切换机位与景别（如 3/4 主视角、俯拍/平铺尺度参照、手持或宠物互动中景、侧视/开合前后状态对比、局部特写），任意两张不得重复机位、景别与图文结构。
- textlessScene=true 或全局无字时，textBlocks=[]，靠画面叙事传达使用场景。
- referenceCrop 仅允许用于 shotRole="detail_closeup" 的局部关键构造（其余槽位设为 null，避免切碎商品）；仅当首图含多个不同款式需要隔离目标时，在顶层设置 productReferenceCrop（保留完整轮廓），否则为 null。
- 接触或动作可能遮挡、改变关键重复结构时，在本图 prompt 写明已确认的数量和排列。
- 仅在有清晰参照物时加入尺度参照（手握持、A4 纸、手机等），尺寸线仅在两端点明确可见时使用；不将模糊原图印字放大重绘。
- 保持真实单位（пара/пары/пар、шт.、рул.、уп.、лист.），禁止 ×N；新增可见文字全部写在 textBlocks[].text，不把制作说明写进画面。`

const defaultImageRule = `为 Ozon 商品生成当前这一张独立 3:4 竖版商业图片（禁止拼图或组图总览）。
1. 商品身份与保真：以首张参考图（或组合装成员绑定参考）锁定颜色、款式、纹理、结构、配件与真实装配关系；不混用相邻物件结构，保留本体真实印字与图案，忽略 1688 原图促销水印件数、边框店标及包装膜反光。局部放大窗口与原图对应同一实物，窗口边缘残留碎片不补全。
2. 真实使用场景与强主体分离：按当前分镜呈现自然光欧式/北欧居家或车载使用场景（Slot 1 海报尤须保证真实使用语境 + 明暗/色温反差 + 浅景深虚化背景，让主体在手机缩略图一眼突出），严禁出现中式文字配角、中式插座或廉价荧光彩底；透明材质拍在连续衬底上，靠折射与边缘光体现通透，不穿模不悬浮。
3. 安装与接触：按三维真实受力/接合面摆放，道具保持正常材质与不透明度；人手或宠物比例自然真实。
4. 低文字密度排版：严格只渲染 Exact copy 中给出的文字，字号层级清晰、留白充足、俄语小数用逗号（20,5 см）、现代无衬线字体，严禁将制作说明写进画面；Exact copy 为空时输出纯无字场景图。数量遵循传入事实与规范单位，未知不标。`

const defaultReviewRule = `Ozon 质检：核对同款颜色、结构、配件、物理接触与真实装配（人物人脸不同及自然边缘裁切记为正常，不报 error）。
核对 7 项核心标准：
1. 3:4 比例合规，商品无变形、错色、部件丢失或透明穿模；
2. 主图（Slot 1）是否实现使用场景化电商海报、强主体分离、UI 安全区无遮挡（避开右上角与底部 15%）、文字块 <=3 且低密度高级；
3. 数量与单位是否严格一致：small(<=4) 精准可数；grouped(5–19) 整洁堆叠/分组；bulk(>=20) 整包/整叠+1–2抽出单品即可（豁免逐个数清，不得误判缺件）；双/对用 пара/пары/пар 不可误写 шт.；禁止 ×N；不抄 1688 水印错误件数；
4. 西里尔字母拼写、小数逗号与可读性准确，无残余中文/乱码/制作指令；
5. 场景符合欧式/北欧自然光语境，无中式文字配角/插座或荧光影楼底；
6. 附图是否兑现其绑定的卖点传达目标，无全套扎堆局部放大框或复制主图全貌；
7. 保持图片，仅对明确错误报 error，轻微瑕疵记 warning。`

var defaultCompositionV14 = map[string]string{
	"grounding": `已启用确认的 composition 销售组合：各成员关联参考共同锚定成员身份（未出现在首图的成员以其绑定参考为准）。严格保留各自轮廓、颜色与原始单位，禁止混形或擅自汇总不匹配的总件数。`,
	"analysis":  `组合装分析：为能提供成员外观的图片填写 memberIds 与 locator，单独成员图用 bundle_member；不猜测绑定。`,
	"planning": `组合装规划：每张 section 填写 display:{mode:complete|members|detail,members:[{memberId,quantity,presentation:"countable"|"grouped"|"bulk"}],framing}，以及 quantityCopyBindings:[{memberId,text}]。
- 首张主图必须 mode="complete"：1–4 件用 countable（代表件入用 + 其余件同框清晰可数）；5–19 件用 grouped（整洁叠放/扇形/分组）；>=20 件耗材用 bulk（整包/整叠/整卷 + 1–2 个抽出展示单品，严禁硬画几十个散件）。混合套装按成员分别生效（如 1 主件 countable + 20 卷耗材 bulk）。
- quantityCopyBindings 铁律：只记录「实际逐字出现在本图 copy 中」的成员数量短语（例如 copy 写了“Шарики — 6 шт.”才绑定 {memberId:"ball",text:"Шарики — 6 шт."}）；copy 未写明某成员数字时不得列入 quantityCopyBindings，本图 copy 无任何成员数字时返回 []；“Комплект”等总称不绑定到成员。
- 俄语成员数量一律用规范单位（шт.、пара/пары/пар、рул.、уп.、лист.、фл.），禁止“6 шариков”类无单位数字与 ×N；无字模式 copy="" 且 quantityCopyBindings=[]。`,
	"direction": `组合装分镜：按 display 成员级 presentation（countable/grouped/bulk）安排主副构图，先确保成员与数量空间再排角标。仅在 shotRole="detail_closeup" 时按需填写 memberReferenceCrops，其余槽位返回 []；quantityCopyBindings 仅保留逐字出现在本图 textBlocks 中的片段（无则 []），严格保持规范单位、禁止 ×N。`,
	"review":    `组合装质检：按 referenceImageOrder 与 display.members[].presentation 核对：countable 逐一可数；grouped 体量与堆叠合理；bulk 有整包/整叠+抽出单品且角标正确即合格（豁免逐个数清）；混合装各成员不混形；双/对用 пара/пары/пар、卷用 рул.，严禁 ×N；局部图不因缺少其他成员报错。`,
}

var defaultCompositionRule = defaultCompositionV14["grounding"] + "\n" +
	defaultCompositionV14["analysis"] + "\n" +
	defaultCompositionV14["planning"] + "\n" +
	defaultCompositionV14["direction"] + "\n" +
	defaultCompositionV14["review"]
