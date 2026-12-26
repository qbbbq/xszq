export const testPlaces = ['high', 'mid', 'low'].flatMap((prefix, row) =>
  ['wide_left', 'left', 'center', 'right', 'wide_right'].map((suffix, column) => ({
    code: `${prefix}_${suffix}`, row, column,
    label: ['靠前', '平行', '靠后'][row] + ['左边路', '左路', '居中', '右路', '右边路'][column],
  })))
