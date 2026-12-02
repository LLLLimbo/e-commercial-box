import React, { useMemo, useState } from 'react';
import { Segmented, Space, Tag, Typography } from 'antd';
import type { TrendPoint } from '@/types/admin';

type MetricKey = 'successImages' | 'redeemedQuota' | 'newUsers';

interface MetricMeta {
  key: MetricKey;
  label: string;
  color: string;
  unit: string;
}

const METRIC_OPTIONS: MetricMeta[] = [
  { key: 'successImages', label: '成功生图数', color: '#1677ff', unit: '张' },
  { key: 'redeemedQuota', label: '核销额度', color: '#52c41a', unit: '张' },
  { key: 'newUsers', label: '新注册用户', color: '#722ed1', unit: '人' },
];

export interface TrendChartProps {
  data: TrendPoint[];
}

export const TrendChart: React.FC<TrendChartProps> = ({ data }) => {
  const [metric, setMetric] = useState<MetricKey>('successImages');
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const activeMeta = useMemo(
    () => METRIC_OPTIONS.find((item) => item.key === metric) ?? METRIC_OPTIONS[0],
    [metric],
  );

  const width = 680;
  const height = 220;
  const padLeft = 48;
  const padRight = 48;
  const padTop = 20;
  const padBottom = 32;
  const innerW = width - padLeft - padRight;
  const innerH = height - padTop - padBottom;

  const maxVal = useMemo(() => {
    const rawMax = data.reduce((acc, item) => Math.max(acc, item[metric]), 0);
    return rawMax > 0 ? Math.ceil(rawMax * 1.15) : 10;
  }, [data, metric]);

  const points = useMemo(() => {
    const count = Math.max(1, data.length - 1);
    return data.map((item, idx) => {
      const x = padLeft + (data.length === 1 ? innerW / 2 : (idx / count) * innerW);
      const val = item[metric];
      const y = padTop + innerH - (val / maxVal) * innerH;
      return { x, y, val, item };
    });
  }, [data, innerH, innerW, maxVal, metric]);

  const polylinePoints = points.map((p) => `${p.x},${p.y}`).join(' ');
  const areaPath = points.length
    ? `M ${points[0].x},${padTop + innerH} L ${points.map((p) => `${p.x},${p.y}`).join(' L ')} L ${points[points.length - 1].x},${padTop + innerH} Z`
    : '';

  const activePoint = hoverIdx !== null ? points[hoverIdx] : points[points.length - 1];

  return (
    <div>
      <Space
        style={{ width: '100%', justifyContent: 'space-between', marginBottom: 12 }}
        wrap
      >
        <Segmented
          value={metric}
          onChange={(val) => setMetric(val as MetricKey)}
          options={METRIC_OPTIONS.map((m) => ({ label: m.label, value: m.key }))}
        />
        {activePoint ? (
          <Space size="small">
            <Tag color="blue">{activePoint.item.date}</Tag>
            <Typography.Text strong>
              {activeMeta.label}: {activePoint.val} {activeMeta.unit}
            </Typography.Text>
            {metric === 'successImages' ? (
              <Typography.Text type="secondary">
                (失败 {activePoint.item.failedImages} 张)
              </Typography.Text>
            ) : null}
          </Space>
        ) : null}
      </Space>

      <svg
        viewBox={`0 0 ${width} ${height}`}
        style={{ width: '100%', height: 220, display: 'block' }}
        role="img"
        aria-label={`近7日${activeMeta.label}趋势图`}
      >
        {[0, 0.25, 0.5, 0.75, 1].map((ratio) => {
          const y = padTop + innerH * (1 - ratio);
          const tick = Math.round(maxVal * ratio);
          return (
            <g key={ratio}>
              <line
                x1={padLeft}
                y1={y}
                x2={width - padRight}
                y2={y}
                stroke="#f0f0f0"
                strokeWidth="1"
              />
              <text
                x={padLeft - 8}
                y={y + 4}
                textAnchor="end"
                fontSize="11"
                fill="#8c8c8c"
              >
                {tick}
              </text>
            </g>
          );
        })}

        {areaPath ? (
          <path d={areaPath} fill={activeMeta.color} fillOpacity="0.1" />
        ) : null}

        {points.length > 1 ? (
          <polyline
            fill="none"
            stroke={activeMeta.color}
            strokeWidth="2.5"
            points={polylinePoints}
          />
        ) : null}

        {points.map((pt, idx) => (
          <g
            key={pt.item.date}
            onMouseEnter={() => setHoverIdx(idx)}
            onMouseLeave={() => setHoverIdx(null)}
            style={{ cursor: 'pointer' }}
          >
            <circle
              cx={pt.x}
              cy={pt.y}
              r={hoverIdx === idx ? 6 : 4}
              fill="#ffffff"
              stroke={activeMeta.color}
              strokeWidth="2.5"
            />
            <text
              x={pt.x}
              y={height - 8}
              textAnchor="middle"
              fontSize="11"
              fill="#595959"
            >
              {pt.item.date}
            </text>
          </g>
        ))}
      </svg>
    </div>
  );
};
