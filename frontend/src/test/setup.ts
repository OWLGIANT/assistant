import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

// jsdom 未实现滚动方法，仅用于满足页面自动滚动副作用。
Element.prototype.scrollIntoView = vi.fn()

// use-stick-to-bottom 通过 ResizeObserver 跟踪消息高度，jsdom 中提供空实现。
class ResizeObserverMock {
  observe() {}
  unobserve() {}
  disconnect() {}
}
vi.stubGlobal('ResizeObserver', ResizeObserverMock)

// Vitest 未开启 globals，需显式在每条用例后卸载组件，避免 DOM 累积。
afterEach(() => cleanup())
