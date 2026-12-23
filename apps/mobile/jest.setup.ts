// In-memory expo-secure-store so screens can run without a device keystore.
const mockKeystore = new Map<string, string>();

jest.mock("expo-secure-store", () => ({
  AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY: 1,
  getItemAsync: jest.fn(async (k: string) => mockKeystore.get(k) ?? null),
  setItemAsync: jest.fn(async (k: string, v: string) => void mockKeystore.set(k, v)),
  deleteItemAsync: jest.fn(async (k: string) => void mockKeystore.delete(k)),
}));

beforeEach(() => {
  mockKeystore.clear();
  jest.clearAllMocks(); // reset call counts, keep implementations
});
