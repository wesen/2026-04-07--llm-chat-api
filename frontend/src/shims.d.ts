declare module 'react' {
  export type FormEvent = any;
  export type ReactNode = any;
  export const StrictMode: any;
  export function useEffect(effect: (...args: any[]) => any, deps?: any[]): void;
  export function useMemo<T>(factory: () => T, deps: any[]): T;
  export function useRef<T>(value: T): { current: T };
  export function useState<T>(value: T | (() => T)): [T, (next: T | ((prev: T) => T)) => void];
}

declare module 'react-dom/client' {
  export function createRoot(element: Element | DocumentFragment): { render(node: any): void };
}

declare module 'react-redux' {
  export function Provider(props: any): any;
  export function useDispatch<T = any>(): T;
  export function useSelector<TSelected = any>(selector: any): TSelected;
  export function useStore<T = any>(): T;
  export type TypedUseSelectorHook<TState> = <TSelected>(selector: (state: TState) => TSelected) => TSelected;
}

declare module '@reduxjs/toolkit' {
  export interface PayloadAction<T = any> {
    type: string;
    payload: T;
  }
  export function createSlice(options: any): any;
  export function configureStore(options: any): any;
}

declare namespace JSX {
  interface IntrinsicAttributes {
    key?: any;
  }
  interface IntrinsicElements {
    [elemName: string]: any;
  }
}

interface ImportMeta {
  env: Record<string, string | undefined>;
}


declare module 'react/jsx-runtime' {
  export const Fragment: any;
  export function jsx(type: any, props: any, key?: any): any;
  export function jsxs(type: any, props: any, key?: any): any;
}
