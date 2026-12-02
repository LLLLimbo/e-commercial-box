import '@testing-library/jest-dom';

if (!window.matchMedia) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: () => {},
      removeListener: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false,
    }),
  });
}

if (!URL.createObjectURL) {
  URL.createObjectURL = () => 'blob:mock-preview-url';
}
if (!URL.revokeObjectURL) {
  URL.revokeObjectURL = () => {};
}
