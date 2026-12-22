# Draw the calculator's own cube logo at the Windows icon sizes.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$sizes = 16, 24, 32, 48, 64, 128, 256
$images = foreach ($size in $sizes) {
    $bmp = [System.Drawing.Bitmap]::new($size,$size)
    $canvas = [System.Drawing.Graphics]::FromImage($bmp)
    $canvas.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
    $canvas.ScaleTransform($size/46, $size/46)
    $canvas.TranslateTransform(2,0)
    function Add-Face([string]$color, [int[]]$coords) {
        $brush = [System.Drawing.SolidBrush]::new([System.Drawing.ColorTranslator]::FromHtml($color))
        [System.Drawing.Point[]]$points = for($i=0; $i -lt $coords.Length; $i+=2) {
            [System.Drawing.Point]::new($coords[$i], $coords[$i+1])
        }
        $canvas.FillPolygon($brush, $points)
        $brush.Dispose()
    }
    Add-Face '#199672' (1,12,21,1,41,12,21,23)
    Add-Face '#10745c' (1,14,20,25,20,45,1,34)
    Add-Face '#084f45' (41,14,22,25,22,45,41,34)
    Add-Face '#9be3ad' (7,13,12,9,18,8,24,8,33,11,26,16,19,17,12,15,24,11)
    Add-Face '#9be3ad' (5,20,16,26,16,29,5,23)
    Add-Face '#9be3ad' (5,26,12,30,12,33,5,29)
    $canvas.Dispose()
    $buf = [System.IO.MemoryStream]::new()
    $bmp.Save($buf,[System.Drawing.Imaging.ImageFormat]::Png)
    $bmp.Dispose()
    ,$buf.ToArray()
    $buf.Dispose()
}
$writer = [System.IO.BinaryWriter]::new([System.IO.File]::Create((Join-Path $PSScriptRoot 'icon.ico')))
try {
    $writer.Write([uint16]0)
    $writer.Write([uint16]1)
    $writer.Write([uint16]$sizes.Length)
    $offset = 6 + 16 * $sizes.Length
    for ($i=0; $i -lt $sizes.Length; $i++) {
        $writer.Write([byte]($sizes[$i] % 256))
        $writer.Write([byte]($sizes[$i] % 256))
        $writer.Write([uint16]0)
        $writer.Write([uint16]1)
        $writer.Write([uint16]32)
        $writer.Write([int]$images[$i].Length)
        $writer.Write([int]$offset)
        $offset += $images[$i].Length
    }
    foreach ($bytes in $images) { $writer.Write([byte[]]$bytes) }
} finally { $writer.Dispose() }
