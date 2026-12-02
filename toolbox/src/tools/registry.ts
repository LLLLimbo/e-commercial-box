export interface ToolboxModule {
  id: string;
  name: string;
  shortName: string;
  icon: 'image' | 'calculator' | 'search';
  status: 'active' | 'coming_soon';
  baseRoute: string;
  description: string;
}

export const TOOLBOX_REGISTRY: ToolboxModule[] = [
  {
    id: 'ozon-detail-studio',
    name: 'Ozon 一键详情图',
    shortName: 'Ozon 生图',
    icon: 'image',
    status: 'active',
    baseRoute: '/ozon-detail-studio',
    description: '单商品纯俄语 3:4 商品卡与富文本详情图一站式 AI 工作室',
  },
  {
    id: 'ozon-pricing',
    name: 'Ozon 利润定价计算器',
    shortName: '定价',
    icon: 'calculator',
    status: 'coming_soon',
    baseRoute: '/ozon-pricing',
    description: '基于 Ozon 佣金、跨境物流与汇率自动核算毛利率（敬请期待）',
  },
  {
    id: 'ozon-listing-seo',
    name: 'Ozon 俄语标题与 SEO 优化',
    shortName: 'SEO',
    icon: 'search',
    status: 'coming_soon',
    baseRoute: '/ozon-listing-seo',
    description: '高转化俄语核心词挖掘与类目属性关键词智能补全（敬请期待）',
  },
];

export function getActiveToolModules(): ToolboxModule[] {
  return TOOLBOX_REGISTRY.filter((m) => m.status === 'active');
}

export function getToolModuleById(id: string): ToolboxModule | undefined {
  return TOOLBOX_REGISTRY.find((m) => m.id === id);
}
