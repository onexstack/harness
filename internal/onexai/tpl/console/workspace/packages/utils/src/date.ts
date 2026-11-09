import dayjs from 'dayjs';
import relativeTime from 'dayjs/plugin/relativeTime';
import 'dayjs/locale/zh-cn';

dayjs.extend(relativeTime);
dayjs.locale('zh-cn');

export { dayjs };

/**
 * 格式化日期
 * @param date - 日期
 * @param format - 格式化模板
 * @returns 格式化后的日期字符串
 */
export function formatDate(
  date: string | number | Date | dayjs.Dayjs,
  format = 'YYYY-MM-DD HH:mm:ss'
): string {
  return dayjs(date).format(format);
}

/**
 * 获取相对时间
 * @param date - 日期
 * @returns 相对时间字符串
 */
export function getRelativeTime(date: string | number | Date | dayjs.Dayjs): string {
  return dayjs(date).fromNow();
}

/**
 * 判断是否是有效日期
 * @param date - 日期
 * @returns 是否有效
 */
export function isValidDate(date: unknown): boolean {
  return dayjs(date as string | number | Date).isValid();
}

/**
 * 获取日期范围
 * @param start - 开始日期
 * @param end - 结束日期
 * @returns 日期数组
 */
export function getDateRange(
  start: string | number | Date,
  end: string | number | Date
): dayjs.Dayjs[] {
  const dates: dayjs.Dayjs[] = [];
  let current = dayjs(start);
  const endDate = dayjs(end);

  while (current.isBefore(endDate) || current.isSame(endDate, 'day')) {
    dates.push(current);
    current = current.add(1, 'day');
  }

  return dates;
}
