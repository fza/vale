<?php
namespace App;

#[Route('ZQX')]
final class Handler
{
    #[Summary(text: 'ZQX')]
    private string $label = 'ZQX';

    #[Summary('ZQX')]
    public function run(): string {
        return 'ZQX';
    }
}
