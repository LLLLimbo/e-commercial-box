import React, { useEffect, useRef, useState } from 'react';
import {
  AlertTriangle,
  ChevronDown,
  ChevronRight,
  Gem,
  Lock,
  Minus,
  Plus,
  RefreshCw,
  Sparkles,
  Star,
  Trash2,
  Upload,
} from 'lucide-react';
import type {
  BundleMember,
  LocalReferenceImage,
  ProjectRecord,
  QuotaSummary,
  ReferenceRole,
  SaleMode,
} from '@/types/domain';
import { formatBytes } from '@/utils/format';
import { validateImageUpload } from '@/utils/validation';

interface OzonCreationStudioProps {
  project: ProjectRecord;
  quota: QuotaSummary;
  analyzing: boolean;
  startingRun: boolean;
  onChangeProject: (next: ProjectRecord) => void;
  onAnalyze: () => Promise<void>;
  onStartRun: () => Promise<void>;
  onOpenRedeem: () => void;
}

const ROLE_LABELS: Record<ReferenceRole, string> = {
  same_product: '同款整体',
  detail: '同款细节',
  angle: '其他角度',
  evidence: '参数证据（仅文本事实）',
  variant: '其他变体',
  bundle_member: '套装成员',
  excluded: '不使用',
};

const QUICK_VISUAL_TAGS = ['+纯静物不带人', '+无字纯图', '+浅色极简'];

export const OzonCreationStudio: React.FC<OzonCreationStudioProps> = ({
  project,
  quota,
  analyzing,
  startingRun,
  onChangeProject,
  onAnalyze,
  onStartRun,
  onOpenRedeem,
}) => {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [infoExpanded, setInfoExpanded] = useState(true);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [dragOver, setDragOver] = useState(false);

  const mainImage = project.references.find((r) => r.isMainAnchor) ?? project.references[0];
  const totalRefsBytes = project.references.reduce((sum, r) => sum + r.fileSize, 0);
  const totalOutputCount = project.heroCount + project.detailCount;
  const isZeroQuota = quota.availableQuota <= 0;
  const isInsufficient = !isZeroQuota && quota.availableQuota < totalOutputCount;

  const appendFiles = (files: FileList | File[]) => {
    setUploadError(null);
    let runningBytes = totalRefsBytes;
    const added: LocalReferenceImage[] = [];

    for (const file of Array.from(files)) {
      const err = validateImageUpload(file, runningBytes);
      if (err) {
        setUploadError(err);
        continue;
      }
      runningBytes += file.size;
      const isFirst = project.references.length === 0 && added.length === 0;
      added.push({
        id: `ref-${Date.now()}-${Math.random().toString(16).slice(2, 6)}`,
        rawFile: file,
        fileName: file.name || `paste-${Date.now()}.png`,
        mimeType: file.type,
        fileSize: file.size,
        previewUrl: URL.createObjectURL(file),
        role: isFirst ? 'same_product' : 'detail',
        memberIds: [],
        isMainAnchor: isFirst,
      });
    }

    if (added.length > 0) {
      onChangeProject({
        ...project,
        references: [...project.references, ...added],
      });
    }
  };

  // Ctrl+V / Cmd+V clipboard paste when not focused in text inputs
  useEffect(() => {
    const handlePaste = (e: ClipboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA')) {
        return;
      }
      const items = e.clipboardData?.items;
      if (!items) return;
      const imageFiles: File[] = [];
      for (const item of Array.from(items)) {
        if (item.type.startsWith('image/')) {
          const f = item.getAsFile();
          if (f) imageFiles.push(f);
        }
      }
      if (imageFiles.length > 0) {
        e.preventDefault();
        appendFiles(imageFiles);
      }
    };
    window.addEventListener('paste', handlePaste);
    return () => window.removeEventListener('paste', handlePaste);
  });

  const handleSetMainAnchor = (refId: string) => {
    const picked = project.references.find((r) => r.id === refId);
    if (!picked) return;
    const others = project.references
      .filter((r) => r.id !== refId)
      .map((r) => ({ ...r, isMainAnchor: false }));
    onChangeProject({
      ...project,
      references: [{ ...picked, isMainAnchor: true, role: 'same_product' }, ...others],
    });
  };

  const handleRemoveRef = (refId: string) => {
    const remaining = project.references.filter((r) => r.id !== refId);
    if (remaining.length > 0 && !remaining.some((r) => r.isMainAnchor)) {
      remaining[0] = { ...remaining[0], isMainAnchor: true, role: 'same_product' };
    }
    onChangeProject({ ...project, references: remaining });
  };

  const updateProduct = (patch: Partial<ProjectRecord['ozonProduct']>) => {
    onChangeProject({
      ...project,
      ozonProduct: { ...project.ozonProduct, ...patch },
      name: patch.title !== undefined && patch.title.trim() ? patch.title.trim().slice(0, 40) : project.name,
    });
  };

  const updateBundleMember = (memberId: string, patch: Partial<BundleMember>) => {
    updateProduct({
      bundleMembers: project.ozonProduct.bundleMembers.map((m) =>
        m.id === memberId ? { ...m, ...patch } : m,
      ),
    });
  };

  const toggleQuickTag = (tag: string) => {
    const clean = tag.replace(/^\+/, '');
    const current = project.userDirection.trim();
    if (current.includes(clean)) return;
    onChangeProject({
      ...project,
      userDirection: current ? `${current}，${clean}` : clean,
    });
  };

  const handlePrimaryAction = () => {
    if (isZeroQuota || isInsufficient) {
      onOpenRedeem();
      return;
    }
    void onStartRun();
  };

  const reanalyzeRemaining = project.analysis
    ? Math.max(0, project.analysis.maxReanalyze - project.analysis.reanalyzeCount)
    : 3;

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%', overflow: 'hidden' }}>
      {/* Two-Column Creation Body (48% Left / 52% Right) */}
      <div
        style={{
          flex: 1,
          minHeight: 0,
          display: 'grid',
          gridTemplateColumns: '48% 52%',
          gap: 16,
          padding: 16,
          overflow: 'hidden',
        }}
      >
        {/* Left 48%: Product Materials & Information */}
        <section
          className="surface-card"
          style={{ padding: 16, overflowY: 'auto', display: 'flex', flexDirection: 'column', gap: 14 }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <h2 style={{ margin: 0, fontSize: 14, fontWeight: 600 }}>[1] 商品素材与资料</h2>
            <span className="tabular-nums" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
              已上传 {project.references.length} 张 · {formatBytes(totalRefsBytes)} / 300 MB
            </span>
          </div>

          {/* Main Identity Anchor Dropzone */}
          <div
            onDragOver={(e) => {
              e.preventDefault();
              setDragOver(true);
            }}
            onDragLeave={() => setDragOver(false)}
            onDrop={(e) => {
              e.preventDefault();
              setDragOver(false);
              if (e.dataTransfer.files.length > 0) appendFiles(e.dataTransfer.files);
            }}
            onClick={() => !mainImage && fileInputRef.current?.click()}
            style={{
              borderRadius: 14,
              border: `1.5px dashed ${dragOver ? 'var(--brand-primary)' : 'var(--border-subtle)'}`,
              background: dragOver ? 'var(--brand-pill-bg)' : 'var(--bg-elevated)',
              padding: 14,
              display: 'flex',
              alignItems: 'center',
              gap: 14,
              minHeight: 148,
              cursor: mainImage ? 'default' : 'pointer',
              transition: 'all 180ms var(--ease-gemini)',
            }}
          >
            {mainImage ? (
              <>
                <img
                  src={mainImage.previewUrl}
                  alt={mainImage.fileName}
                  style={{
                    width: 90,
                    aspectRatio: '3 / 4',
                    objectFit: 'cover',
                    borderRadius: 10,
                    border: '2px solid var(--brand-primary)',
                    background: '#fff',
                  }}
                />
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div style={{ display: 'inline-flex', alignItems: 'center', gap: 5, fontSize: 11.5, fontWeight: 600, color: 'var(--brand-primary)', marginBottom: 4 }}>
                    <Star size={12} fill="currentColor" /> 主图身份锚点（第 1 张锁定）
                  </div>
                  <div style={{ fontSize: 12.5, fontWeight: 500, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                    {mainImage.fileName}
                  </div>
                  <div style={{ fontSize: 11.5, color: 'var(--text-muted)', marginTop: 4 }}>
                    拖拽更多图片到此、使用 Ctrl+V 粘贴截图，或点击下方按钮添加
                  </div>
                  <button
                    type="button"
                    onClick={() => fileInputRef.current?.click()}
                    className="pill-btn"
                    style={{
                      marginTop: 8,
                      padding: '4px 12px',
                      background: 'var(--bg-surface)',
                      border: '1px solid var(--border-subtle)',
                      fontSize: 12,
                      display: 'inline-flex',
                      alignItems: 'center',
                      gap: 5,
                    }}
                  >
                    <Upload size={12} /> 继续上传参考图
                  </button>
                </div>
              </>
            ) : (
              <div style={{ width: '100%', textAlign: 'center', color: 'var(--text-secondary)' }}>
                <Upload size={22} style={{ color: 'var(--brand-primary)', marginBottom: 6 }} />
                <div style={{ fontWeight: 600, fontSize: 13 }}>拖拽商品图片 / Ctrl+V 粘贴 / 点击选择</div>
                <div style={{ fontSize: 11.5, color: 'var(--text-muted)', marginTop: 2 }}>
                  支持 PNG / JPEG / WebP · 单张 ≤ 20MB · 不设张数上限
                </div>
              </div>
            )}
            <input
              ref={fileInputRef}
              type="file"
              accept="image/png,image/jpeg,image/webp"
              multiple
              style={{ display: 'none' }}
              onChange={(e) => {
                if (e.target.files) appendFiles(e.target.files);
                e.target.value = '';
              }}
            />
          </div>

          {uploadError && (
            <div style={{ fontSize: 12, color: 'var(--semantic-danger)', padding: '6px 10px', borderRadius: 8, background: 'var(--semantic-danger-bg)' }}>
              {uploadError}
            </div>
          )}

          {/* Thumbnail Strip & Click-to-Set-Main */}
          {project.references.length > 0 && (
            <div>
              <div style={{ display: 'flex', gap: 8, overflowX: 'auto', paddingBottom: 4 }}>
                {project.references.map((ref, idx) => (
                  <div
                    key={ref.id}
                    style={{
                      position: 'relative',
                      width: 64,
                      flexShrink: 0,
                      display: 'flex',
                      flexDirection: 'column',
                      alignItems: 'center',
                      gap: 3,
                    }}
                  >
                    <button
                      type="button"
                      onClick={() => handleSetMainAnchor(ref.id)}
                      title={ref.isMainAnchor ? '当前为主图锚点' : '点击设为主图（身份锚点）'}
                      style={{
                        width: 64,
                        height: 80,
                        borderRadius: 10,
                        overflow: 'hidden',
                        padding: 0,
                        border: ref.isMainAnchor ? '2px solid var(--brand-primary)' : '1px solid var(--border-subtle)',
                      }}
                    >
                      <img
                        src={ref.previewUrl}
                        alt={ref.fileName}
                        style={{ width: '100%', height: '100%', objectFit: 'cover' }}
                      />
                    </button>
                    {!ref.isMainAnchor && (
                      <button
                        type="button"
                        aria-label={`移除 ${ref.fileName}`}
                        onClick={() => handleRemoveRef(ref.id)}
                        style={{
                          position: 'absolute',
                          top: 2,
                          right: 2,
                          width: 18,
                          height: 18,
                          borderRadius: 9999,
                          background: 'rgba(0,0,0,0.6)',
                          color: '#fff',
                          display: 'inline-flex',
                          alignItems: 'center',
                          justifyContent: 'center',
                        }}
                      >
                        <Trash2 size={10} />
                      </button>
                    )}
                    <span style={{ fontSize: 10.5, color: ref.isMainAnchor ? 'var(--brand-primary)' : 'var(--text-muted)', fontWeight: ref.isMainAnchor ? 600 : 400 }}>
                      {ref.isMainAnchor ? '★图1(主)' : `图${idx + 1}`}
                    </span>
                  </div>
                ))}
                <button
                  type="button"
                  onClick={() => fileInputRef.current?.click()}
                  style={{
                    width: 64,
                    height: 80,
                    borderRadius: 10,
                    border: '1px dashed var(--border-subtle)',
                    background: 'var(--bg-elevated)',
                    color: 'var(--text-secondary)',
                    display: 'flex',
                    flexDirection: 'column',
                    alignItems: 'center',
                    justifyContent: 'center',
                    gap: 4,
                    fontSize: 11,
                    flexShrink: 0,
                  }}
                >
                  <Plus size={15} />
                  <span>添加</span>
                </button>
              </div>
              <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                点击任意缩略图可设为主图（身份锚点）
              </div>
            </div>
          )}

          {/* Collapsible Product Details */}
          <div style={{ borderTop: '1px solid var(--border-hairline)', paddingTop: 10 }}>
            <button
              type="button"
              onClick={() => setInfoExpanded((v) => !v)}
              style={{
                width: '100%',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                fontWeight: 600,
                fontSize: 13,
                padding: '2px 0',
              }}
            >
              <span>商品资料（按需填写）</span>
              {infoExpanded ? <ChevronDown size={15} /> : <ChevronRight size={15} />}
            </button>

            {infoExpanded && (
              <div className="gemini-collapse" style={{ display: 'flex', flexDirection: 'column', gap: 10, marginTop: 10 }}>
                <div>
                  <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>
                    原始商品标题（可选，≤ 2000 字）
                  </label>
                  <input
                    type="text"
                    maxLength={2000}
                    value={project.ozonProduct.title}
                    onChange={(e) => updateProduct({ title: e.target.value })}
                    placeholder="例如：304不锈钢便携保温杯 500ml 车载弹盖随行杯"
                    style={{
                      width: '100%',
                      padding: '8px 10px',
                      borderRadius: 'var(--radius-card)',
                      border: '1px solid var(--border-subtle)',
                      background: 'var(--bg-elevated)',
                    }}
                  />
                </div>

                <div>
                  <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>
                    规格与真实资料（可选，≤ 12000 字）
                  </label>
                  <textarea
                    rows={3}
                    maxLength={12000}
                    value={project.ozonProduct.specifications}
                    onChange={(e) => updateProduct({ specifications: e.target.value })}
                    placeholder="填写已知尺寸、材质、成分、容量等真实参数（未知参数请留空，系统不编造）"
                    style={{
                      width: '100%',
                      padding: '8px 10px',
                      borderRadius: 'var(--radius-card)',
                      border: '1px solid var(--border-subtle)',
                      background: 'var(--bg-elevated)',
                      resize: 'vertical',
                    }}
                  />
                </div>

                {/* Sale Mode 3-way selector */}
                <div>
                  <div style={{ fontSize: 12, color: 'var(--text-secondary)', marginBottom: 6 }}>
                    售卖形式
                  </div>
                  <div style={{ display: 'flex', gap: 8 }}>
                    {(
                      [
                        { key: 'regular', label: '常规商品' },
                        { key: 'multipack', label: '同款多件装' },
                        { key: 'bundle', label: '组合套装' },
                      ] as Array<{ key: SaleMode; label: string }>
                    ).map((opt) => {
                      const active = project.ozonProduct.saleMode === opt.key;
                      return (
                        <button
                          key={opt.key}
                          type="button"
                          onClick={() => updateProduct({ saleMode: opt.key })}
                          className="pill-btn"
                          style={{
                            padding: '5px 12px',
                            fontSize: 12,
                            fontWeight: active ? 600 : 400,
                            background: active ? 'var(--brand-pill-bg)' : 'var(--bg-elevated)',
                            color: active ? 'var(--brand-pill-text)' : 'var(--text-secondary)',
                            border: '1px solid var(--border-hairline)',
                          }}
                        >
                          {opt.label}
                        </button>
                      );
                    })}
                  </div>
                </div>

                {project.ozonProduct.saleMode === 'regular' && (
                  <div>
                    <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>
                      售卖数量（可选，留空时不默认 1 件）
                    </label>
                    <input
                      type="text"
                      value={project.ozonProduct.saleQuantity}
                      onChange={(e) => updateProduct({ saleQuantity: e.target.value })}
                      placeholder="例：1件 / 2双 / 留空不默认"
                      style={{
                        width: '100%',
                        padding: '7px 10px',
                        borderRadius: 'var(--radius-card)',
                        border: '1px solid var(--border-subtle)',
                        background: 'var(--bg-elevated)',
                      }}
                    />
                  </div>
                )}

                {project.ozonProduct.saleMode === 'multipack' && (
                  <div className="elevated-card" style={{ padding: 10, display: 'grid', gridTemplateColumns: '1fr 70px 64px', gap: 8 }}>
                    <input
                      type="text"
                      value={project.ozonProduct.multipackMember.name}
                      onChange={(e) =>
                        updateProduct({
                          multipackMember: { ...project.ozonProduct.multipackMember, name: e.target.value },
                        })
                      }
                      placeholder="单品名称（如 化妆刷）"
                      style={{ padding: '6px 8px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-surface)' }}
                    />
                    <input
                      type="number"
                      min={1}
                      value={project.ozonProduct.multipackMember.quantity}
                      onChange={(e) =>
                        updateProduct({
                          multipackMember: {
                            ...project.ozonProduct.multipackMember,
                            quantity: Math.max(1, Number(e.target.value) || 1),
                          },
                        })
                      }
                      className="tabular-nums"
                      style={{ padding: '6px 8px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-surface)' }}
                    />
                    <input
                      type="text"
                      value={project.ozonProduct.multipackMember.unit}
                      onChange={(e) =>
                        updateProduct({
                          multipackMember: { ...project.ozonProduct.multipackMember, unit: e.target.value },
                        })
                      }
                      placeholder="单位"
                      style={{ padding: '6px 8px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-surface)' }}
                    />
                  </div>
                )}

                {project.ozonProduct.saleMode === 'bundle' && (
                  <div className="elevated-card gemini-collapse" style={{ padding: 10, display: 'flex', flexDirection: 'column', gap: 8 }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 12 }}>
                      <span style={{ fontWeight: 600 }}>组合套装成员列表（整体固定 1 套）</span>
                      <button
                        type="button"
                        onClick={() =>
                          updateProduct({
                            bundleMembers: [
                              ...project.ozonProduct.bundleMembers,
                              {
                                id: `b-${Date.now()}`,
                                name: '',
                                quantity: 1,
                                unit: '个',
                              },
                            ],
                          })
                        }
                        style={{ color: 'var(--brand-primary)', fontWeight: 600 }}
                      >
                        + 添加成员
                      </button>
                    </div>
                    {project.ozonProduct.bundleMembers.map((member) => (
                      <div key={member.id} style={{ display: 'grid', gridTemplateColumns: '1fr 64px 56px 26px', gap: 6, alignItems: 'center' }}>
                        <input
                          type="text"
                          value={member.name}
                          onChange={(e) => updateBundleMember(member.id, { name: e.target.value })}
                          placeholder="成员名称"
                          style={{ padding: '5px 8px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-surface)' }}
                        />
                        <input
                          type="number"
                          min={1}
                          value={member.quantity}
                          onChange={(e) =>
                            updateBundleMember(member.id, { quantity: Math.max(1, Number(e.target.value) || 1) })
                          }
                          className="tabular-nums"
                          style={{ padding: '5px 8px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-surface)' }}
                        />
                        <input
                          type="text"
                          value={member.unit}
                          onChange={(e) => updateBundleMember(member.id, { unit: e.target.value })}
                          placeholder="单位"
                          style={{ padding: '5px 8px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-surface)' }}
                        />
                        <button
                          type="button"
                          disabled={project.ozonProduct.bundleMembers.length <= 2}
                          onClick={() =>
                            updateProduct({
                              bundleMembers: project.ozonProduct.bundleMembers.filter((m) => m.id !== member.id),
                            })
                          }
                          style={{ color: 'var(--text-muted)' }}
                        >
                          <Trash2 size={13} />
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}
          </div>

          {/* Reference Role & Member Binding */}
          {project.references.length > 0 && (
            <div style={{ borderTop: '1px solid var(--border-hairline)', paddingTop: 10 }}>
              <div style={{ fontWeight: 600, fontSize: 13, marginBottom: 8 }}>
                参考图用途与成员绑定
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                {project.references.map((ref, idx) => (
                  <div
                    key={ref.id}
                    className="elevated-card"
                    style={{ padding: '7px 10px', display: 'flex', flexDirection: 'column', gap: 6 }}
                  >
                    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                      <span style={{ fontSize: 12, fontWeight: 600 }}>图{idx + 1}</span>
                      {ref.isMainAnchor ? (
                        <span style={{ fontSize: 12, color: 'var(--brand-primary)', display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                          <Lock size={12} /> 同款整体（身份锚点锁定）
                        </span>
                      ) : (
                        <select
                          value={ref.role}
                          onChange={(e) => {
                            const role = e.target.value as ReferenceRole;
                            onChangeProject({
                              ...project,
                              references: project.references.map((r) =>
                                r.id === ref.id ? { ...r, role } : r,
                              ),
                            });
                          }}
                          style={{
                            flex: 1,
                            padding: '4px 8px',
                            borderRadius: 8,
                            border: '1px solid var(--border-subtle)',
                            background: 'var(--bg-surface)',
                            fontSize: 12,
                          }}
                        >
                          {Object.entries(ROLE_LABELS).map(([k, v]) => (
                            <option key={k} value={k}>
                              {v}
                            </option>
                          ))}
                        </select>
                      )}
                    </div>

                    {!ref.isMainAnchor && ref.role === 'variant' && (
                      <label style={{ fontSize: 11.5, color: 'var(--text-secondary)', display: 'flex', alignItems: 'center', gap: 6 }}>
                        <input
                          type="checkbox"
                          checked={Boolean(ref.variantConfirmed)}
                          onChange={(e) =>
                            onChangeProject({
                              ...project,
                              references: project.references.map((r) =>
                                r.id === ref.id ? { ...r, variantConfirmed: e.target.checked } : r,
                              ),
                            })
                          }
                        />
                        <span>确认将此变体图用于专门变体对照图</span>
                      </label>
                    )}

                    {project.ozonProduct.saleMode === 'bundle' && !ref.isMainAnchor && (
                      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center', fontSize: 11.5 }}>
                        <span style={{ color: 'var(--text-muted)' }}>关联成员:</span>
                        {project.ozonProduct.bundleMembers.map((m) => {
                          const checked = ref.memberIds.includes(m.id);
                          return (
                            <label key={m.id} style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                              <input
                                type="checkbox"
                                checked={checked}
                                onChange={(e) => {
                                  const nextIds = e.target.checked
                                    ? [...ref.memberIds, m.id]
                                    : ref.memberIds.filter((id) => id !== m.id);
                                  onChangeProject({
                                    ...project,
                                    references: project.references.map((r) =>
                                      r.id === ref.id ? { ...r, memberIds: nextIds } : r,
                                    ),
                                  });
                                }}
                              />
                              <span>{m.name || '未命名成员'}</span>
                            </label>
                          );
                        })}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}
        </section>

        {/* Right 52%: Spec Config & AI Recognition */}
        <section
          className="surface-card"
          style={{ padding: 16, overflowY: 'auto', display: 'flex', flexDirection: 'column', gap: 14 }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <h2 style={{ margin: 0, fontSize: 14, fontWeight: 600 }}>[2] 规格配置与 AI 识别</h2>
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              {['Ozon 平台', 'Русский 俄语', '3:4 竖版', '标准画质'].map((badge) => (
                <span
                  key={badge}
                  style={{
                    fontSize: 11,
                    fontWeight: 500,
                    padding: '2px 9px',
                    borderRadius: 9999,
                    background: 'var(--bg-elevated)',
                    border: '1px solid var(--border-hairline)',
                    color: 'var(--text-secondary)',
                  }}
                >
                  {badge}
                </span>
              ))}
            </div>
          </div>

          {/* AI Product Recognition Card */}
          <div
            className="elevated-card"
            style={{
              padding: 14,
              display: 'flex',
              flexDirection: 'column',
              gap: 10,
              position: 'relative',
            }}
          >
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 7, fontWeight: 600, fontSize: 13 }}>
                <Sparkles
                  size={16}
                  className={analyzing ? 'gemini-sparkle-spin' : undefined}
                  style={{ color: 'var(--brand-primary)' }}
                />
                <span>商品智能识别</span>
              </div>
              <button
                type="button"
                disabled={analyzing || project.references.length === 0 || (project.analysis !== null && reanalyzeRemaining <= 0)}
                onClick={() => {
                  if (isZeroQuota) {
                    onOpenRedeem();
                    return;
                  }
                  void onAnalyze();
                }}
                className="pill-btn tabular-nums"
                style={{
                  padding: '4px 12px',
                  background: 'var(--bg-surface)',
                  border: '1px solid var(--border-subtle)',
                  fontSize: 12,
                  color: 'var(--brand-primary)',
                  fontWeight: 600,
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: 5,
                }}
              >
                <RefreshCw size={12} className={analyzing ? 'gemini-sparkle-spin' : undefined} />
                <span>
                  {analyzing
                    ? '识别中...'
                    : project.analysis
                      ? `重新识别 (剩余${reanalyzeRemaining}次免费)`
                      : '开始 AI 识别 (免费)'}
                </span>
              </button>
            </div>

            {analyzing ? (
              <div className="gemini-shimmer-box" style={{ height: 64, borderRadius: 10 }} />
            ) : project.analysis ? (
              <div className="gemini-fade-block" style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <div style={{ fontSize: 13, fontWeight: 600 }}>
                  已识别：{project.analysis.productName}
                  <span style={{ fontWeight: 400, fontSize: 12, color: 'var(--text-muted)', marginLeft: 8 }}>
                    {project.analysis.category}
                  </span>
                </div>
                <div style={{ fontSize: 12, color: 'var(--text-secondary)' }}>
                  {project.analysis.visibleStructureSummary}
                </div>
                {project.analysis.sellingPoints && project.analysis.sellingPoints.length > 0 && (
                  <div
                    data-testid="analysis-selling-points"
                    style={{
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 4,
                      paddingTop: 4,
                      borderTop: '1px dashed var(--border-hairline)',
                    }}
                  >
                    <div style={{ fontSize: 11.5, fontWeight: 600, color: 'var(--text-secondary)' }}>
                      提炼核心卖点（用于 7 图规划）
                    </div>
                    {project.analysis.sellingPoints.slice(0, 4).map((sp) => (
                      <div
                        key={sp.id}
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: 6,
                          fontSize: 11.5,
                          color: 'var(--text-secondary)',
                        }}
                      >
                        <span
                          style={{
                            fontSize: 10,
                            fontWeight: 600,
                            padding: '1px 6px',
                            borderRadius: 9999,
                            background:
                              sp.priority === 'high' ? 'var(--brand-pill-bg)' : 'var(--bg-surface)',
                            color:
                              sp.priority === 'high' ? 'var(--brand-pill-text)' : 'var(--text-muted)',
                            border: '1px solid var(--border-hairline)',
                            flexShrink: 0,
                          }}
                        >
                          {sp.priority === 'high' ? '主推' : sp.priority === 'medium' ? '常规' : '补充'}
                        </span>
                        <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                          {sp.benefit}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
                {project.analysis.uncertainties.map((warn, i) => (
                  <div
                    key={i}
                    style={{
                      fontSize: 12,
                      color: 'var(--semantic-warning)',
                      background: 'var(--semantic-warning-bg)',
                      padding: '4px 8px',
                      borderRadius: 8,
                      display: 'flex',
                      alignItems: 'center',
                      gap: 5,
                    }}
                  >
                    <AlertTriangle size={13} /> <span>{warn}</span>
                  </div>
                ))}
              </div>
            ) : (
              <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                上传商品图片后可免费识别主体结构与事实摘要（需账户可用额度 ≥ 1 张防刷门禁）。
              </div>
            )}
          </div>

          {/* Count Configuration */}
          <div style={{ borderTop: '1px solid var(--border-hairline)', paddingTop: 12, display: 'flex', flexDirection: 'column', gap: 10 }}>
            <div style={{ fontWeight: 600, fontSize: 13 }}>生成张数配置（标准画质 3:4 · 1 张 = 1 额度）</div>

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div>
                <div style={{ fontWeight: 500 }}>商品卡图片（主图 + 附图）</div>
                <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>第 1 张为 Ozon 搜索主图，支持 0–10 张</div>
              </div>
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                <button
                  type="button"
                  aria-label="减少商品卡张数"
                  disabled={project.heroCount <= 0 || (project.heroCount === 1 && project.detailCount === 0)}
                  onClick={() => onChangeProject({ ...project, heroCount: Math.max(0, project.heroCount - 1) })}
                  className="pill-btn"
                  style={{ width: 28, height: 28, border: '1px solid var(--border-subtle)', display: 'inline-flex', alignItems: 'center', justifyContent: 'center' }}
                >
                  <Minus size={13} />
                </button>
                <span className="tabular-nums" style={{ width: 28, textAlign: 'center', fontWeight: 600, fontSize: 14 }}>
                  {project.heroCount}
                </span>
                <button
                  type="button"
                  aria-label="增加商品卡张数"
                  disabled={project.heroCount >= 10}
                  onClick={() => onChangeProject({ ...project, heroCount: Math.min(10, project.heroCount + 1) })}
                  className="pill-btn"
                  style={{ width: 28, height: 28, border: '1px solid var(--border-subtle)', display: 'inline-flex', alignItems: 'center', justifyContent: 'center' }}
                >
                  <Plus size={13} />
                </button>
              </div>
            </div>

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div>
                <div style={{ fontWeight: 500 }}>富文本详情图</div>
                <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>深入拆解参数与使用场景，支持 0–20 张</div>
              </div>
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                <button
                  type="button"
                  aria-label="减少详情图张数"
                  disabled={project.detailCount <= 0 || (project.detailCount === 1 && project.heroCount === 0)}
                  onClick={() => onChangeProject({ ...project, detailCount: Math.max(0, project.detailCount - 1) })}
                  className="pill-btn"
                  style={{ width: 28, height: 28, border: '1px solid var(--border-subtle)', display: 'inline-flex', alignItems: 'center', justifyContent: 'center' }}
                >
                  <Minus size={13} />
                </button>
                <span className="tabular-nums" style={{ width: 28, textAlign: 'center', fontWeight: 600, fontSize: 14 }}>
                  {project.detailCount}
                </span>
                <button
                  type="button"
                  aria-label="增加详情图张数"
                  disabled={project.detailCount >= 20}
                  onClick={() => onChangeProject({ ...project, detailCount: Math.min(20, project.detailCount + 1) })}
                  className="pill-btn"
                  style={{ width: 28, height: 28, border: '1px solid var(--border-subtle)', display: 'inline-flex', alignItems: 'center', justifyContent: 'center' }}
                >
                  <Plus size={13} />
                </button>
              </div>
            </div>
          </div>

          {/* Custom Visual Direction + Quick Tags */}
          <div style={{ borderTop: '1px solid var(--border-hairline)', paddingTop: 12, display: 'flex', flexDirection: 'column', gap: 8 }}>
            <div style={{ fontWeight: 600, fontSize: 13 }}>自定义视觉要求（可选）</div>
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              {QUICK_VISUAL_TAGS.map((tag) => (
                <button
                  key={tag}
                  type="button"
                  onClick={() => toggleQuickTag(tag)}
                  className="pill-btn"
                  style={{
                    padding: '3px 10px',
                    fontSize: 11.5,
                    background: 'var(--bg-elevated)',
                    border: '1px solid var(--border-hairline)',
                    color: 'var(--text-secondary)',
                  }}
                >
                  {tag}
                </button>
              ))}
            </div>
            <textarea
              rows={2}
              maxLength={1200}
              value={project.userDirection}
              onChange={(e) => onChangeProject({ ...project, userDirection: e.target.value })}
              placeholder="输入配色、背景风格或构图偏好（如：浅色大理石台面、突出耐摔卖点）..."
              style={{
                width: '100%',
                padding: '8px 10px',
                borderRadius: 'var(--radius-card)',
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-elevated)',
                resize: 'vertical',
              }}
            />
          </div>

          {/* Smooth Advanced Mode Toggle */}
          <div
            className="elevated-card"
            style={{
              padding: 12,
              display: 'flex',
              flexDirection: 'column',
              gap: 6,
            }}
          >
            <label style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', cursor: 'pointer' }}>
              <div>
                <div style={{ fontWeight: 600, fontSize: 13 }}>高级模式（生图前核对俄语文案）</div>
                <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                  关闭时默认一键自动直出；开启后可在生图前人工微调每张图俄语文案
                </div>
              </div>
              <input
                type="checkbox"
                checked={project.advancedMode}
                onChange={(e) => onChangeProject({ ...project, advancedMode: e.target.checked })}
                style={{ width: 18, height: 18, accentColor: 'var(--brand-primary)' }}
              />
            </label>
          </div>
        </section>
      </div>

      {/* Sticky Bottom Budget Bar */}
      <footer
        data-testid="budget-bar"
        style={{
          padding: '10px 20px',
          background: isZeroQuota || isInsufficient ? 'var(--semantic-warning-bg)' : 'var(--bg-surface)',
          borderTop: '1px solid var(--border-hairline)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 16,
          transition: 'background-color 200ms var(--ease-gemini)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 12.5 }}>
          {isZeroQuota ? (
            <button
              type="button"
              onClick={onOpenRedeem}
              style={{
                color: 'var(--semantic-warning)',
                fontWeight: 600,
                display: 'inline-flex',
                alignItems: 'center',
                gap: 6,
              }}
            >
              <Gem size={15} />
              <span>当前可用额度为 0，请先输入兑换码激活额度（点击立即兑换，已填资料不会丢失）</span>
            </button>
          ) : isInsufficient ? (
            <span className="tabular-nums" style={{ color: 'var(--semantic-warning)', fontWeight: 600 }}>
              当前可用额度 {quota.availableQuota} 张，不足本次预计消耗 {totalOutputCount} 张，请先兑换激活或调低张数
            </span>
          ) : (
            <span className="tabular-nums" style={{ color: 'var(--text-secondary)' }}>
              预计消耗：<strong style={{ color: 'var(--text-primary)' }}>{totalOutputCount} 张额度</strong>
              （当前可用 {quota.availableQuota} 张 · 永久有效）· 仅落盘成功扣费
            </span>
          )}
        </div>

        <button
          type="button"
          disabled={startingRun || project.references.length === 0 || totalOutputCount < 1}
          onClick={handlePrimaryAction}
          className="gemini-btn-ai tabular-nums"
          style={{ padding: '9px 22px', display: 'inline-flex', alignItems: 'center', gap: 7 }}
        >
          <Sparkles size={15} />
          <span>
            {isZeroQuota || isInsufficient
              ? '输入兑换码激活额度'
              : startingRun
                ? '正在提交任务...'
                : project.advancedMode
                  ? `生成俄语文案方案（下一步 · ${totalOutputCount}张）`
                  : `一键生成 ${totalOutputCount} 张图片`}
          </span>
        </button>
      </footer>
    </div>
  );
};
