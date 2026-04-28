import { create } from 'zustand';
import type { User, Job, TshirtConfig, Order } from '../types';

interface AppState {
  // Auth
  user: User | null;
  token: string | null;
  isAuthenticated: boolean;
  setAuth: (user: User, token: string) => void;
  logout: () => void;
  updateCredits: (credits: number) => void;

  // Config
  config: TshirtConfig | null;
  setConfig: (config: TshirtConfig) => void;

  // Customizer
  selectedColor: string;
  selectedType: string;
  selectedSize: string;
  designImageUrl: string;
  previewImageUrl: string;
  setSelectedColor: (color: string) => void;
  setSelectedType: (type: string) => void;
  setSelectedSize: (size: string) => void;
  setDesignImageUrl: (url: string) => void;
  setPreviewImageUrl: (url: string) => void;
  resetCustomizer: () => void;

  // Jobs
  currentJob: Job | null;
  setCurrentJob: (job: Job | null) => void;

  // Orders
  orders: Order[];
  setOrders: (orders: Order[]) => void;
}

export const useStore = create<AppState>((set) => ({
  // Auth
  user: (() => {
    try {
      const stored = localStorage.getItem('user');
      return stored ? JSON.parse(stored) : null;
    } catch { return null; }
  })(),
  token: localStorage.getItem('token'),
  isAuthenticated: !!localStorage.getItem('token'),

  setAuth: (user, token) => {
    localStorage.setItem('token', token);
    localStorage.setItem('user', JSON.stringify(user));
    set({ user, token, isAuthenticated: true });
  },

  logout: () => {
    localStorage.removeItem('token');
    localStorage.removeItem('user');
    set({ user: null, token: null, isAuthenticated: false });
  },

  updateCredits: (credits) =>
    set((state) => ({
      user: state.user ? { ...state.user, credits } : null,
    })),

  // Config
  config: null,
  setConfig: (config) => set({ config }),

  // Customizer
  selectedColor: 'Black',
  selectedType: 'round-neck',
  selectedSize: 'M',
  designImageUrl: '',
  previewImageUrl: '',
  setSelectedColor: (color) => set({ selectedColor: color }),
  setSelectedType: (type) => set({ selectedType: type }),
  setSelectedSize: (size) => set({ selectedSize: size }),
  setDesignImageUrl: (url) => set({ designImageUrl: url }),
  setPreviewImageUrl: (url) => set({ previewImageUrl: url }),
  resetCustomizer: () =>
    set({
      selectedColor: 'Black',
      selectedType: 'round-neck',
      selectedSize: 'M',
      designImageUrl: '',
      previewImageUrl: '',
      currentJob: null,
    }),

  // Jobs
  currentJob: null,
  setCurrentJob: (job) => set({ currentJob: job }),

  // Orders
  orders: [],
  setOrders: (orders) => set({ orders }),
}));
