import type { ModalProps } from 'antd';

export function buildSolidModalProps(onCancel: () => void): ModalProps {
  return {
    destroyOnHidden: true,
    onCancel,
    styles: {
      content: { backgroundColor: '#ffffff' },
      mask: { backgroundColor: 'rgba(0, 0, 0, 0.45)' },
    },
  };
}
