import React, { useEffect, useRef, useState } from 'react';
import {
  ChevronDown,
  ChevronRight,
  Lock,
  Plus,
  Star,
  Trash2,
  Upload,
} from 'lucide-react';
import type {
  BundleMember,
  LocalReferenceImage,
  ProjectRecord,
  ReferenceRole,
  SaleMode,
} from '@/types/domain';
import { formatBytes } from '@/utils/format';
import { validateImageUpload } from '@/utils/validation';

const ROLE_LABELS: Record<ReferenceRole, string> = {
  same_product: '同款整体',
  detail: '同款细节',
  angle: '其他角度',
  evidence: '参数证据（仅文本事实）',
  variant: '其他变体',
  bundle_member: '套装成员',
  excluded: '不使用',
};

interface ProductMaterialsPanelProps {
  project: ProjectRecord;
  onChangeProject: (next: ProjectRecord) => void;
}

export const ProductMaterialsPanel: React.FC<ProductMaterialsPanelProps> = ({
  project,
  onChangeProject,
}) => {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [infoExpanded, setInfoExpanded] = useState(true);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [dragOver, setDragOver] = useState(false);

  const mainImage = project.references.find((r) => r.isMainAnchor) ?? project.references[0];
  const totalRefsBytes = project.references.reduce((sum, r) => sum + r.fileSize, 0);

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

  const appendFilesRef = useRef(appendFiles);
  appendFilesRef.current = appendFiles;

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
        appendFilesRef.current(imageFiles);
      }
    };
    window.addEventListener('paste', handlePaste);
    return () => window.removeEventListener('paste', handlePaste);
  }, []);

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

  return (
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
  );
};
