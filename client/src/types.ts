export interface ContainerInfo {
  id: string;
  name: string;
  image: string;
  state: string;
  status: string;
  memoryUsageBytes: number;
  memoryLimitBytes: number;
  cpuPercent: number;
  restartCount: number;
}

export interface SystemInfo {
  memTotalKB: number;
  memUsedKB: number;
  memFreeKB: number;
  memUsedPct: number;
  buffersKB: number;
  cachedKB: number;
  slabKB: number;
  swapTotalKB: number;
  swapUsedKB: number;
}
