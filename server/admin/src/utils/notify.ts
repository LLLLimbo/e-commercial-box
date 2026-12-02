import { message as staticMessage } from 'antd';
import type { MessageInstance } from 'antd/es/message/interface';

let activeMessage: MessageInstance | null = null;

export function registerMessageApi(instance: MessageInstance | null): void {
  activeMessage = instance;
}

export const notify = {
  success(content: string): void {
    const api = activeMessage ?? staticMessage;
    void api.success(content);
  },
  error(content: string): void {
    const api = activeMessage ?? staticMessage;
    void api.error(content);
  },
  warning(content: string): void {
    const api = activeMessage ?? staticMessage;
    void api.warning(content);
  },
  info(content: string): void {
    const api = activeMessage ?? staticMessage;
    void api.info(content);
  },
};
